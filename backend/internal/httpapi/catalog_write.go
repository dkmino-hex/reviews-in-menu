package httpapi

import (
	"errors"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"review-breaker/backend/internal/application"
	"review-breaker/backend/internal/domain"
)

func catalogError(w http.ResponseWriter, err error) {
	var invalid domain.Invalid
	var stale application.StaleIngredients
	switch {
	case errors.As(err, &invalid):
		fail(w, 400, string(invalid))
	case errors.As(err, &stale):
		reply(w, 409, map[string]any{"error": stale.Error(), "code": "stale_ingredients", "ingredient_ids": stale})
	case errors.Is(err, domain.ErrArchived), errors.Is(err, domain.ErrMove):
		fail(w, 409, err.Error())
	case errors.Is(err, application.ErrDuplicate):
		fail(w, 409, "Название или связь уже используется")
	case errors.Is(err, application.ErrLinked):
		fail(w, 409, "Запись используется или связанный объект больше не существует. Проверьте связи.")
	case errors.Is(err, application.ErrKey):
		fail(w, 409, "Этот ключ уже использован для создания блюда с другими данными")
	case errors.Is(err, application.ErrStale):
		reply(w, 409, map[string]string{"error": "Данные изменились. Обновите и проверьте изменения.", "code": "stale_version"})
	case errors.Is(err, application.ErrMissing):
		fail(w, 404, "Запись не найдена")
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
	version := in.Version + 1
	if id == 0 {
		version = 1
	}
	id, err := s.catalog.Directory(r.Context(), u.ID, "category", id, application.DirectoryInput{Name: in.Name, Version: in.Version}, false)
	if err != nil {
		catalogError(w, err)
		return
	}
	reply(w, 200, category{ID: id, Name: in.Name, Version: version})
}

var dishRequestKey = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

func (s server) saveDish(w http.ResponseWriter, r *http.Request) {
	u, ok := s.require(w, r, true)
	if !ok {
		return
	}
	var in application.DishInput
	if !decode(w, r, &in) {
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

	id, err := s.catalog.SaveDish(r.Context(), u.ID, id, in, key)
	if errors.Is(err, application.ErrLinked) {
		fail(w, 400, "Выберите существующую категорию")
		return
	}
	if err != nil {
		catalogError(w, err)
		return
	}
	reply(w, 200, map[string]int64{"id": id})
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
	err = s.catalog.DeleteEntry(r.Context(), admin.ID, table, id, version)
	if err != nil {
		catalogError(w, err)
		return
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
	err := s.catalog.SetVisibility(r.Context(), admin.ID, id, in.Version, *in.Visible)
	if err != nil {
		catalogError(w, err)
		return
	}
	w.WriteHeader(204)
}
