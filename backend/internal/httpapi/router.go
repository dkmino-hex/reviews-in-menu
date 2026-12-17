package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"mime"
	"net/http"
	"strconv"
	"strings"

	"review-breaker/backend/internal/application"
)

type server struct {
	catalog    application.Catalog
	quality    application.Quality
	accounts   application.Accounts
	reviews    application.Reviews
	menu       application.MenuReader
	management application.ManagementReader
	reports    application.Reports
	photos     application.PhotoReader
	secure     bool
}

type Readers interface {
	application.MenuReader
	application.ManagementReader
	application.Reports
	application.PhotoReader
}

func New(catalog application.Catalog, quality application.Quality, users application.Accounts, reviews application.Reviews, queries Readers, ping func(context.Context) error, secure bool) http.Handler {
	s := server{catalog, quality, users, reviews, queries, queries, queries, queries, secure}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/health", func(w http.ResponseWriter, r *http.Request) {
		reply(w, 200, map[string]string{"status": "ok"})
	})
	mux.HandleFunc("GET /ready", func(w http.ResponseWriter, r *http.Request) {
		if err := ping(r.Context()); err != nil {
			fail(w, 503, "База данных недоступна")
			return
		}
		reply(w, 200, map[string]string{"status": "ok"})
	})
	s.catalogRoutes(mux)
	s.managementRoutes(mux)
	s.accountRoutes(mux)
	s.reviewRoutes(mux)
	mux.HandleFunc("GET /api/v1/admin/rating-analytics", s.ratingAnalytics)
	return http.NewCrossOriginProtection().Handler(mux)
}

func reply(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func fail(w http.ResponseWriter, status int, message string) {
	reply(w, status, map[string]string{"error": message})
}

func internal(w http.ResponseWriter, err error) {
	log.Printf("request failed: %T", err)
	fail(w, 500, "Не удалось выполнить запрос")
}

func decode(w http.ResponseWriter, r *http.Request, value any) bool {
	media, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if media != "application/json" {
		fail(w, 415, "Требуется application/json")
		return false
	}
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32<<10))
	d.DisallowUnknownFields()
	if err := d.Decode(value); err != nil {
		fail(w, 400, "Неверные данные")
		return false
	}
	if err := d.Decode(new(any)); !errors.Is(err, io.EOF) {
		fail(w, 400, "Ожидается один объект JSON")
		return false
	}
	return true
}

func pathID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		fail(w, 404, "Запись не найдена")
		return 0, false
	}
	return id, true
}

func optionalID(value string) (int64, bool) {
	if value == "" {
		return 0, true
	}
	id, err := strconv.ParseInt(value, 10, 64)
	return id, err == nil && id > 0
}

func clean(value string) string { return strings.TrimSpace(value) }
