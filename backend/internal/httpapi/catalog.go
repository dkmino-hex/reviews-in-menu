package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
)

type category struct {
	ID      int64  `json:"id"`
	Name    string `json:"name"`
	Version int    `json:"version"`
}

type dishInput struct {
	CategoryID  int64    `json:"category_id"`
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Ingredients string   `json:"ingredients"`
	Price       string   `json:"price"`
	Portion     *string  `json:"portion"`
	Unit        *string  `json:"unit"`
	Aliases     []string `json:"aliases"`
	Version     int      `json:"version"`
	Visible     *bool    `json:"visible,omitempty"`
}

type dish struct {
	dishInput
	ID            int64           `json:"id"`
	Photo         *string         `json:"photo"`
	AverageRating *float64        `json:"average_rating"`
	RatingCount   int64           `json:"rating_count"`
	ReviewExcerpt *string         `json:"review_excerpt"`
	Opinions      json.RawMessage `json:"opinions"`
	MyReviewState *string         `json:"my_review_state,omitempty"`
}

const opinionPeriod = `created_at >= (((now() AT TIME ZONE 'Europe/Moscow')::date-29)::timestamp AT TIME ZONE 'Europe/Moscow')
    AND created_at <= now()`

const dishColumns = `d.id,d.category_id,d.name,d.description,d.ingredients,d.price::text,d.portion_value::text,d.portion_unit,d.image_key,
    ARRAY(SELECT alias FROM dish_alias WHERE dish_id=d.id ORDER BY alias),
    ratings.average, ratings.count,
    (SELECT CASE WHEN char_length(r.body)>160 THEN left(r.body,160)||'…' ELSE r.body END
     FROM review r WHERE r.dish_id=d.id AND r.publication_state='published' AND r.body<>''
     ORDER BY r.created_at DESC,r.id DESC LIMIT 1),
    json_build_object(
        'sample', (SELECT count(*) FROM published_review_sentiment WHERE dish_id=d.id AND ` + opinionPeriod + `),
        'tones', (SELECT coalesce(json_object_agg(tone,n),'{}'::json) FROM (
            SELECT tone,count(*) AS n FROM published_review_sentiment WHERE dish_id=d.id AND ` + opinionPeriod + `
            GROUP BY tone
        ) counts),
        'highlights', (SELECT coalesce(json_agg(p ORDER BY p.count DESC,p.label,p.tone),'[]'::json) FROM (
            SELECT label,tone,count(DISTINCT author_id) AS count FROM published_review_opinion
            WHERE dish_id=d.id AND ` + opinionPeriod + `
              AND (NOT demo OR NOT EXISTS (SELECT 1 FROM published_review_opinion
                  WHERE dish_id=d.id AND NOT demo AND ` + opinionPeriod + `))
            GROUP BY label,tone HAVING bool_and(demo) OR count(DISTINCT author_id)>=2
            ORDER BY count DESC,label,tone LIMIT 3
        ) p)
    ), d.version, d.visible`

const dishSource = ` FROM dish d CROSS JOIN LATERAL (
    SELECT avg(r.rating)::float8 AS average, count(*) AS count
    FROM review r WHERE r.dish_id=d.id AND r.publication_state='published'
) ratings`

func readDish(row pgx.CollectableRow) (dish, error) {
	var d dish
	err := row.Scan(&d.ID, &d.CategoryID, &d.Name, &d.Description, &d.Ingredients, &d.Price, &d.Portion, &d.Unit, &d.Photo, &d.Aliases, &d.AverageRating, &d.RatingCount, &d.ReviewExcerpt, &d.Opinions, &d.Version, &d.Visible, &d.MyReviewState)
	if d.Photo != nil {
		*d.Photo = "/api/v1/photos/" + *d.Photo
	}
	return d, err
}

func (s server) catalogRoutes(m *http.ServeMux) {
	m.HandleFunc("GET /api/v1/categories", s.categories)
	m.HandleFunc("GET /api/v1/ingredients", s.ingredients)
	m.HandleFunc("GET /api/v1/admin/dishes", s.dishes)
	m.HandleFunc("GET /api/v1/admin/dishes/{id}", s.dish)
	m.HandleFunc("PATCH /api/v1/admin/dishes/{id}/visibility", s.dishVisibility)
	m.HandleFunc("DELETE /api/v1/admin/dishes/{id}", s.deleteCatalogEntry)
	m.HandleFunc("DELETE /api/v1/admin/categories/{id}", s.deleteCatalogEntry)
	m.HandleFunc("GET /api/v1/dishes", s.dishes)
	m.HandleFunc("GET /api/v1/dishes/{id}", s.dish)
	m.HandleFunc("GET /api/v1/photos/{key}", s.photo)
	m.HandleFunc("POST /api/v1/admin/categories", s.saveCategory)
	m.HandleFunc("PUT /api/v1/admin/categories/{id}", s.saveCategory)
	m.HandleFunc("POST /api/v1/admin/dishes", s.saveDish)
	m.HandleFunc("PUT /api/v1/admin/dishes/{id}", s.saveDish)
	m.HandleFunc("PUT /api/v1/admin/dishes/{id}/photo", s.changePhoto)
	m.HandleFunc("DELETE /api/v1/admin/dishes/{id}/photo", s.changePhoto)
}

func pageNumber(w http.ResponseWriter, r *http.Request) (int, bool) {
	value := r.URL.Query().Get("page")
	if value == "" {
		return 1, true
	}
	page, err := strconv.Atoi(value)
	if err != nil || page < 1 || page > 10000 {
		fail(w, 400, "Неверный номер страницы")
		return 0, false
	}
	return page, true
}

func pageReply[T any](w http.ResponseWriter, items []T) {
	more := len(items) > 20
	if more {
		items = items[:20]
	}
	if items == nil {
		items = []T{}
	}
	reply(w, 200, struct {
		Items   []T  `json:"items"`
		HasMore bool `json:"has_more"`
	}{items, more})
}

func (s server) categories(w http.ResponseWriter, r *http.Request) {
	rows, err := s.db.Query(r.Context(), "SELECT id,name,version FROM category ORDER BY name,id")
	if err != nil {
		internal(w, err)
		return
	}
	result, err := pgx.CollectRows(rows, pgx.RowToStructByPos[category])
	if err != nil {
		internal(w, err)
		return
	}
	if result == nil {
		result = []category{}
	}
	reply(w, 200, result)
}

func (s server) ingredients(w http.ResponseWriter, r *http.Request) {
	var raw json.RawMessage
	if err := s.db.QueryRow(r.Context(), "SELECT coalesce(json_agg(name ORDER BY name),'[]') FROM (SELECT DISTINCT unnest(ingredient_names) AS name FROM dish WHERE visible) i WHERE name<>''").Scan(&raw); err != nil {
		internal(w, err)
		return
	}
	reply(w, 200, raw)
}

func (s server) dishes(w http.ResponseWriter, r *http.Request) {
	admin := strings.HasPrefix(r.URL.Path, "/api/v1/admin/")
	if admin {
		if _, ok := s.require(w, r, true); !ok {
			return
		}
	}
	visibility := r.URL.Query().Get("visibility")
	excluded := r.URL.Query()["exclude"]
	if (visibility != "" && visibility != "visible" && visibility != "hidden") || len(excluded) > 20 {
		fail(w, 400, "Неверный фильтр меню")
		return
	}
	for i, s := range excluded {
		excluded[i] = strings.ToLower(clean(s))
		if !validText(excluded[i], 600) {
			fail(w, 400, "Неверный ингредиент")
			return
		}
	}
	page, ok := pageNumber(w, r)
	if !ok {
		return
	}
	q := clean(r.URL.Query().Get("q"))
	var categoryID int64
	if raw := r.URL.Query().Get("category"); raw != "" {
		id, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || id <= 0 {
			fail(w, 400, "Неверная категория")
			return
		}
		categoryID = id
	}
	if !utf8.ValidString(q) || utf8.RuneCountInString(q) > 120 || strings.ContainsRune(q, 0) {
		fail(w, 400, "Неверный запрос поиска")
		return
	}
	rows, err := s.db.Query(r.Context(), "SELECT "+dishColumns+", NULL::text"+dishSource+`
        WHERE ($1::bigint=0 OR d.category_id=$1)
          AND (strpos(lower(d.name),lower($2))>0 OR EXISTS (
              SELECT 1 FROM dish_alias WHERE dish_id=d.id AND strpos(lower(alias),lower($2))>0))
        AND ($4 OR d.visible)
        AND ($5='' OR d.visible=($5='visible'))
        AND NOT (d.ingredient_names && coalesce($6::text[],'{}'))
        ORDER BY d.name,d.id LIMIT 21 OFFSET $3`, categoryID, q, (page-1)*20, admin, visibility, excluded)
	if err != nil {
		internal(w, err)
		return
	}
	result, err := pgx.CollectRows(rows, readDish)
	if err != nil {
		internal(w, err)
		return
	}
	pageReply(w, result)
}

func (s server) dish(w http.ResponseWriter, r *http.Request) {
	admin := strings.HasPrefix(r.URL.Path, "/api/v1/admin/")
	if admin {
		if _, ok := s.require(w, r, true); !ok {
			return
		}
	}
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	rows, err := s.db.Query(r.Context(), "SELECT "+dishColumns+`, (
        SELECT r.publication_state FROM review r
        JOIN app_session s ON s.user_id=r.author_id
        JOIN app_user u ON u.id=s.user_id
        WHERE r.dish_id=d.id AND r.publication_state IN ('pending','published','hidden','removed')
          AND s.token_hash=$2 AND s.expires_at>now() AND NOT u.blocked
    )`+dishSource+" WHERE d.id=$1 AND ($3 OR d.visible)", id, sessionHash(r), admin)
	if err != nil {
		internal(w, err)
		return
	}
	d, err := pgx.CollectOneRow(rows, readDish)
	if errors.Is(err, pgx.ErrNoRows) {
		fail(w, 404, "Блюдо не найдено")
		return
	}
	if err != nil {
		internal(w, err)
		return
	}
	reply(w, 200, d)
}
