package httpapi

import (
	"net/http"
	"time"

	"review-breaker/backend/internal/application"
)

func (s server) ratingAnalytics(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.require(w, r, true); !ok {
		return
	}
	q := r.URL.Query()
	from, fromErr := time.Parse(time.DateOnly, q.Get("from"))
	to, toErr := time.Parse(time.DateOnly, q.Get("to"))
	group, err := application.ReportGroup(from, to, q.Get("group"))
	if fromErr != nil || toErr != nil || err != nil {
		fail(w, 400, "Проверьте период до 365 дней и группировку")
		return
	}
	categoryID, categoryOK := optionalID(q.Get("category"))
	dishID, dishOK := optionalID(q.Get("dish"))
	if !categoryOK || !dishOK {
		fail(w, 400, "Неверная категория или блюдо")
		return
	}

	report, err := s.reports.Ratings(r.Context(), from, to, group, categoryID, dishID)
	if err != nil {
		internal(w, err)
		return
	}
	reply(w, 200, report)
}
