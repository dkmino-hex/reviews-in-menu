package httpapi

import (
	"context"
	"net/http"
	"slices"
	"strconv"

	"review-breaker/backend/internal/application"
)

func (s server) managementRoutes(m *http.ServeMux) {
	for _, key := range []string{"recipes", "quality", "quality-issues", "quality-actions", "ingredients"} {
		m.HandleFunc("GET /api/v1/admin/"+key, s.list(key))
	}
	for _, key := range []string{"quality-issues", "quality-actions", "ingredients", "ingredient-categories", "quality-categories", "allergens"} {
		m.HandleFunc("GET /api/v1/admin/"+key+"/{id}", s.list(key))
	}
	m.HandleFunc("GET /api/v1/admin/dishes/{id}/recipe", s.list("recipe"))
	m.HandleFunc("PUT /api/v1/admin/dishes/{id}/recipe", write(s, s.catalog.Recipe, func(in *application.RecipeInput) *int { return &in.Version }))
	routes := map[string]http.HandlerFunc{
		"quality-actions": write(s, s.quality.Action, func(in *application.ActionInput) *int { return &in.Version }),
		"quality-issues":  write(s, s.quality.Issue, func(in *application.IssueInput) *int { return &in.Version }),
		"ingredients":     write(s, s.catalog.Ingredient, func(in *application.IngredientInput) *int { return &in.Version }),
	}
	for path, table := range map[string]string{"ingredient-categories": "ingredient_category", "quality-categories": "quality_category", "allergens": "allergen"} {
		routes[path] = write(s, func(ctx context.Context, actor, id int64, in application.DirectoryInput, remove bool) (int64, error) {
			return s.catalog.Directory(ctx, actor, table, id, in, remove)
		}, func(in *application.DirectoryInput) *int { return &in.Version })
	}
	for path, h := range routes {
		m.HandleFunc("POST /api/v1/admin/"+path, h)
		m.HandleFunc("PUT /api/v1/admin/"+path+"/{id}", h)
		m.HandleFunc("DELETE /api/v1/admin/"+path+"/{id}", h)
	}
}

func (s server) list(key string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if _, ok := s.require(w, r, true); !ok {
			return
		}
		page, ok := pageNumber(w, r)
		if !ok {
			return
		}
		q := r.URL.Query()
		p := application.Query{Offset: (page - 1) * 20, Search: clean(q.Get("q")), Status: q.Get("status"), View: q.Get("view")}
		if r.PathValue("id") != "" {
			p.ID, ok = pathID(w, r)
			if !ok {
				return
			}
		}
		if (p.Search != "" && !validText(p.Search, 120)) || !slices.Contains([]string{"", "new", "in_progress", "resolved"}, p.Status) || !slices.Contains([]string{"", "active", "overdue", "archive"}, p.View) {
			fail(w, 400, "Неверный фильтр")
			return
		}
		result, err := s.management.List(r.Context(), key, p)
		if err != nil {
			catalogError(w, err)
			return
		}
		reply(w, 200, result)
	}
}

func write[T any](s server, run func(context.Context, int64, int64, T, bool) (int64, error), version func(*T) *int) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		u, ok := s.require(w, r, true)
		if !ok {
			return
		}
		var id int64
		var in T
		if r.Method != "POST" {
			id, ok = pathID(w, r)
			if !ok {
				return
			}
		}
		remove := r.Method == "DELETE"
		if remove {
			*version(&in), _ = strconv.Atoi(r.URL.Query().Get("version"))
		} else if !decode(w, r, &in) {
			return
		}
		if id != 0 && *version(&in) < 1 {
			fail(w, 400, "Укажите версию записи")
			return
		}
		id, err := run(r.Context(), u.ID, id, in, remove)
		if err != nil {
			catalogError(w, err)
			return
		}
		if remove {
			w.WriteHeader(204)
			return
		}
		reply(w, 200, map[string]int64{"id": id})
	}
}
