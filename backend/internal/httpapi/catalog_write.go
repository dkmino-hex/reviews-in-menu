package httpapi

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

func catalogError(w http.ResponseWriter, err error) {
	var pgerr *pgconn.PgError
	switch {
	case errors.Is(err, errDishRequestMismatch):
		fail(w, 409, "Этот ключ уже использован для создания блюда с другими данными")
	case errors.Is(err, errStale):
		reply(w, 409, map[string]string{"error": "Запись уже изменил другой администратор. Обновите данные.", "code": "stale_version"})
	case errors.Is(err, errReferenced):
		fail(w, 409, "Сначала перенесите блюда категории. Блюда с отзывами можно снять с меню.")
	case errors.Is(err, pgx.ErrNoRows):
		fail(w, 404, "Запись не найдена")
	case errors.As(err, &pgerr) && pgerr.Code == "23505":
		fail(w, 409, "Такое название уже есть")
	case errors.As(err, &pgerr) && pgerr.Code == "23503":
		fail(w, 400, "Выберите существующую категорию")
	default:
		internal(w, err)
	}
}

func (s server) saveCategory(w http.ResponseWriter, r *http.Request) {
	u, ok := s.require(w, r, true)
	if !ok {
		return
	}
	var in struct {
		Name    string
		Version int
	}
	if !decode(w, r, &in) {
		return
	}
	in.Name = clean(in.Name)
	if !validText(in.Name, 80) {
		fail(w, 400, "Укажите название категории до 80 символов")
		return
	}
	var id int64
	if r.Method == "PUT" {
		if in.Version < 1 {
			fail(w, 400, "Укажите версию записи")
			return
		}
		id, ok = pathID(w, r)
		if !ok {
			return
		}
	}
	ctx := r.Context()
	version := 1
	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		var before map[string]string
		action := "category.update"
		if r.Method == "POST" {
			action = "category.create"
			if err := tx.QueryRow(ctx, "INSERT INTO category(name) VALUES ($1) RETURNING id", in.Name).Scan(&id); err != nil {
				return err
			}
		} else {
			var err error
			before, err = lockCatalog(ctx, tx, "category", id, in.Version)
			if err != nil {
				return err
			}
			if err := tx.QueryRow(ctx, "UPDATE category SET name=$2,version=version+1 WHERE id=$1 RETURNING version", id, in.Name).Scan(&version); err != nil {
				return err
			}
		}
		return catalogEvent(r, tx, u.ID, action, "category", id, before)
	})
	if err != nil {
		catalogError(w, err)
		return
	}
	reply(w, 200, category{id, in.Name, version})
}

var priceFormat = regexp.MustCompile(`^[0-9]{1,8}(\.[0-9]{1,2})?$`)
var portionFormat = regexp.MustCompile(`^[0-9]{1,6}(\.[0-9]{1,2})?$`)

func validText(value string, max int) bool {
	return value != "" && !strings.ContainsRune(value, 0) && utf8.RuneCountInString(value) <= max
}

func (in *dishInput) validate() string {
	in.Name = clean(in.Name)
	if in.CategoryID <= 0 || !validText(in.Name, 120) {
		return "Укажите категорию и название блюда"
	}
	if len(in.Description) > 6000 || len(in.Ingredients) > 6000 || strings.ContainsRune(in.Description+in.Ingredients, 0) {
		return "Проверьте описание и состав блюда"
	}
	if !priceFormat.MatchString(in.Price) {
		return "Укажите неотрицательную цену с точностью до двух знаков"
	}
	if (in.Portion == nil) != (in.Unit == nil) {
		return "Укажите размер и единицу порции вместе"
	}
	if in.Portion != nil {
		amount, _ := strconv.ParseFloat(*in.Portion, 64)
		if !portionFormat.MatchString(*in.Portion) || amount <= 0 || (*in.Unit != "g" && *in.Unit != "ml") {
			return "Укажите положительный размер порции в граммах или миллилитрах"
		}
	}
	if len(in.Aliases) > 20 {
		return "Допускается до 20 вариантов названия"
	}
	for i, alias := range in.Aliases {
		in.Aliases[i] = strings.ToLower(clean(alias))
		if !validText(in.Aliases[i], 120) {
			return "Проверьте варианты названия"
		}
	}
	slices.Sort(in.Aliases)
	in.Aliases = slices.Compact(in.Aliases)
	return ""
}

var dishRequestKey = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)
var errDishRequestMismatch = errors.New("dish creation key reused with different data")

func (s server) saveDish(w http.ResponseWriter, r *http.Request) {
	u, ok := s.require(w, r, true)
	if !ok {
		return
	}
	var in dishInput
	if !decode(w, r, &in) {
		return
	}
	if message := in.validate(); message != "" {
		fail(w, 400, message)
		return
	}
	var id int64
	var key string
	if r.Method == http.MethodPost {
		key = r.Header.Get("Idempotency-Key")
		if key != "" && !dishRequestKey.MatchString(key) {
			fail(w, 400, "Неверный ключ создания блюда")
			return
		}
	} else {
		if in.Version < 1 {
			fail(w, 400, "Укажите версию записи")
			return
		}
		id, ok = pathID(w, r)
		if !ok {
			return
		}
	}

	id, err := s.persistDish(r, u.ID, in, id, key)
	if err != nil {
		catalogError(w, err)
		return
	}
	reply(w, 200, map[string]int64{"id": id})
}

func (s server) persistDish(r *http.Request, actor int64, in dishInput, id int64, key string) (int64, error) {
	var hash [sha256.Size]byte
	if key != "" {
		canonical, err := json.Marshal(in)
		if err != nil {
			return 0, err
		}
		hash = sha256.Sum256(canonical)
	}
	ctx := r.Context()
	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		if key != "" {
			existing, err := reserveDishCreation(ctx, tx, actor, key, hash)
			if err != nil || existing != 0 {
				id = existing
				return err
			}
		}

		var before map[string]string
		var err error
		action := "dish.create"
		args := []any{in.CategoryID, in.Name, in.Description, in.Ingredients, in.Price, in.Portion, in.Unit}
		if id == 0 {
			err = tx.QueryRow(ctx, `
				INSERT INTO dish(category_id,name,description,ingredients,price,portion_value,portion_unit,visible)
				VALUES($1,$2,$3,$4,$5::text::numeric,$6::text::numeric,$7,coalesce($8,true))
				RETURNING id`, append(args, in.Visible)...).Scan(&id)
		} else {
			action = "dish.update"
			before, err = lockCatalog(ctx, tx, "dish", id, in.Version)
			if err != nil {
				return err
			}
			err = tx.QueryRow(ctx, `
				UPDATE dish SET category_id=$1,name=$2,description=$3,ingredients=$4,price=$5::text::numeric,
					portion_value=$6::text::numeric,portion_unit=$7,visible=coalesce($9,visible),version=version+1
				WHERE id=$8 RETURNING id`, append(args, id, in.Visible)...).Scan(&id)
			if err != nil {
				return err
			}
			_, err = tx.Exec(ctx, "DELETE FROM dish_alias WHERE dish_id=$1", id)
		}
		if err != nil {
			return err
		}
		if len(in.Aliases) > 0 {
			if _, err := tx.Exec(ctx, "INSERT INTO dish_alias SELECT $1,unnest($2::text[])", id, in.Aliases); err != nil {
				return err
			}
		}
		if err := catalogEvent(r, tx, actor, action, "dish", id, before); err != nil {
			return err
		}
		if key == "" {
			return nil
		}
		_, err = tx.Exec(ctx, "UPDATE dish_create_request SET dish_id=$3 WHERE actor_id=$1 AND request_key=$2", actor, key, id)
		return err
	})
	return id, err
}

func reserveDishCreation(ctx context.Context, tx pgx.Tx, actor int64, key string, hash [sha256.Size]byte) (int64, error) {
	inserted, err := tx.Exec(ctx, "INSERT INTO dish_create_request(actor_id,request_key,request_hash) VALUES($1,$2,$3) ON CONFLICT DO NOTHING", actor, key, hash[:])
	if err != nil || inserted.RowsAffected() != 0 {
		return 0, err
	}
	var matches bool
	var id int64
	if err := tx.QueryRow(ctx, "SELECT request_hash=$3,dish_id FROM dish_create_request WHERE actor_id=$1 AND request_key=$2", actor, key, hash[:]).Scan(&matches, &id); err != nil {
		return 0, err
	}
	if !matches {
		return 0, errDishRequestMismatch
	}
	return id, nil
}

var errStale = errors.New("stale version")
var errReferenced = errors.New("entry in use")

func catalogSnapshot(ctx context.Context, tx pgx.Tx, table string, id int64, lock bool) (map[string]string, int, error) {
	// The handler chooses the table independently of request input.
	query := "SELECT to_jsonb(t)-'id'-'version'-'ingredient_names',version FROM " + pgx.Identifier{table}.Sanitize() + " t WHERE id=$1"
	if lock {
		query += " FOR UPDATE"
	}
	var version int
	var raw map[string]json.RawMessage
	if err := tx.QueryRow(ctx, query, id).Scan(&raw, &version); err != nil {
		return nil, 0, err
	}
	values := make(map[string]string, len(raw))
	for key, data := range raw {
		var value string
		if string(data) != "null" && json.Unmarshal(data, &value) != nil {
			value = string(data)
		}
		values[key] = value
	}
	if table == "dish" {
		var aliases string
		if err := tx.QueryRow(ctx, "SELECT coalesce(string_agg(alias,', ' ORDER BY alias),'') FROM dish_alias WHERE dish_id=$1", id).Scan(&aliases); err != nil {
			return nil, 0, err
		}
		values["aliases"] = aliases
	}
	return values, version, nil
}

func lockCatalog(ctx context.Context, tx pgx.Tx, table string, id int64, expected int) (map[string]string, error) {
	values, version, err := catalogSnapshot(ctx, tx, table, id, true)
	if err == nil && version != expected {
		return nil, errStale
	}
	return values, err
}

func catalogEvent(r *http.Request, tx pgx.Tx, actor int64, action, table string, id int64, before map[string]string) error {
	after, _, err := catalogSnapshot(r.Context(), tx, table, id, false)
	if err != nil {
		return err
	}
	changes := fieldChanges(before, after)
	if len(changes) == 0 {
		return nil
	}
	details := make(map[string]string, len(changes))
	for field, change := range changes {
		details[field] = change.Before + " → " + change.After
	}
	return namedEvent(r, tx, actor, action, table, id, after["name"], details, changes)
}

type auditChange struct {
	Before string `json:"before"`
	After  string `json:"after"`
}

func fieldChanges(before, after map[string]string) map[string]auditChange {
	changes := map[string]auditChange{}
	for key, value := range after {
		if before[key] != value {
			changes[key] = auditChange{Before: before[key], After: value}
		}
	}
	return changes
}

func (s server) deleteCatalogEntry(w http.ResponseWriter, r *http.Request) {
	admin, ok := s.require(w, r, true)
	if !ok {
		return
	}
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	version, err := strconv.Atoi(r.URL.Query().Get("version"))
	if err != nil || version < 1 {
		fail(w, 400, "Укажите версию записи")
		return
	}
	table := "dish"
	if strings.Contains(r.URL.Path, "/categories/") {
		table = "category"
	}
	ctx := r.Context()
	var photo string
	err = pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		before, err := lockCatalog(ctx, tx, table, id, version)
		if err != nil {
			return err
		}
		if table == "dish" {
			photo = before["image_key"]
		}
		_, err = tx.Exec(ctx, "DELETE FROM "+pgx.Identifier{table}.Sanitize()+" WHERE id=$1", id)
		var pgerr *pgconn.PgError
		if errors.As(err, &pgerr) && pgerr.Code == "23503" {
			return errReferenced
		}
		if err != nil {
			return err
		}
		return namedEvent(r, tx, admin.ID, table+".delete", table, id, before["name"], before, nil)
	})
	if err != nil {
		catalogError(w, err)
		return
	}
	if photo != "" {
		s.removePhoto(photo)
	}
	w.WriteHeader(204)
}

func (s server) dishVisibility(w http.ResponseWriter, r *http.Request) {
	admin, ok := s.require(w, r, true)
	if !ok {
		return
	}
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in struct {
		Version int
		Visible *bool
	}
	if !decode(w, r, &in) {
		return
	}
	if in.Version < 1 || in.Visible == nil {
		fail(w, 400, "Укажите видимость и версию блюда")
		return
	}
	ctx := r.Context()
	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		before, err := lockCatalog(ctx, tx, "dish", id, in.Version)
		if err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, "UPDATE dish SET visible=$2,version=version+1 WHERE id=$1", id, *in.Visible); err != nil {
			return err
		}
		return catalogEvent(r, tx, admin.ID, "dish.visibility", "dish", id, before)
	})
	if err != nil {
		catalogError(w, err)
		return
	}
	w.WriteHeader(204)
}
