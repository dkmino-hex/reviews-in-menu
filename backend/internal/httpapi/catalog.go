package httpapi

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"review-breaker/backend/internal/application"
	"review-breaker/backend/internal/domain"
)

type dish = application.Dish
type category = application.Category

var validText = domain.ValidText

func (s server) catalogRoutes(m *http.ServeMux) {
	m.HandleFunc("GET /api/v1/categories", s.categories)
	m.HandleFunc("GET /api/v1/ingredients", s.ingredients)
	m.HandleFunc("GET /api/v1/allergens", s.ingredients)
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
	result, err := s.menu.Categories(r.Context())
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
	result, err := s.menu.Options(r.Context(), r.URL.Path == "/api/v1/allergens")
	if err != nil {
		internal(w, err)
		return
	}
	reply(w, 200, result)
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
	allergens := r.URL.Query()["exclude_allergen"]
	for _, a := range allergens {
		if !validText(a, 100) {
			fail(w, 400, "Неверный аллерген")
			return
		}
	}
	if (visibility != "" && visibility != "visible" && visibility != "hidden") || len(excluded) > 20 || len(allergens) > 20 {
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

	f := application.MenuFilter{Admin: admin, Category: categoryID, Search: q, Visibility: visibility, Page: page, Exclude: excluded, Avoid: allergens}
	for key, list := range map[string]*[]int64{"exclude_ingredient_id": &f.Ingredients, "exclude_allergen_id": &f.Allergens} {
		for _, raw := range r.URL.Query()[key] {
			v, e := strconv.ParseInt(raw, 10, 64)
			if e != nil || v < 1 {
				fail(w, 400, "Неверный фильтр меню")
				return
			}
			*list = append(*list, v)
		}
	}
	if len(excluded)+len(f.Ingredients) > 20 || len(allergens)+len(f.Allergens) > 20 {
		fail(w, 400, "Слишком много фильтров")
		return
	}
	result, err := s.menu.Menu(r.Context(), f)
	if err != nil {
		catalogError(w, err)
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
	d, err := s.menu.Dish(r.Context(), id, sessionHash(r), admin)
	if errors.Is(err, application.ErrMissing) {
		fail(w, 404, "Блюдо не найдено")
		return
	}
	if err != nil {
		internal(w, err)
		return
	}
	reply(w, 200, d)
}
