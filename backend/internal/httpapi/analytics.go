package httpapi

import (
	"encoding/json"
	"net/http"
	"time"
)

const reportMaxDays = 365

func (s server) ratingAnalytics(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.require(w, r, true); !ok {
		return
	}
	q := r.URL.Query()
	from, fromErr := time.Parse(time.DateOnly, q.Get("from"))
	to, toErr := time.Parse(time.DateOnly, q.Get("to"))
	if fromErr != nil || toErr != nil || from.Year() < 1 || to.Before(from) || to.After(from.AddDate(0, 0, reportMaxDays-1)) {
		fail(w, 400, "Укажите период от 1 до 365 календарных дней")
		return
	}
	group := q.Get("group")
	if group == "" || group == "auto" {
		group = automaticGroup(from, to)
	}
	if group != "day" && group != "week" && group != "month" {
		fail(w, 400, "Выберите группировку по дням, неделям или месяцам")
		return
	}
	categoryID, categoryOK := optionalID(q.Get("category"))
	dishID, dishOK := optionalID(q.Get("dish"))
	if !categoryOK || !dishOK {
		fail(w, 400, "Неверная категория или блюдо")
		return
	}

	var report json.RawMessage
	if err := s.db.QueryRow(r.Context(), ratingAnalyticsSQL, from, to, group, categoryID, dishID).Scan(&report); err != nil {
		internal(w, err)
		return
	}
	reply(w, 200, report)
}

func automaticGroup(from, to time.Time) string {
	for _, threshold := range []struct {
		months time.Month
		group  string
	}{{1, "day"}, {3, "week"}} {
		target := time.Date(from.Year(), from.Month()+threshold.months, 1, 0, 0, 0, 0, time.UTC)
		last := target.AddDate(0, 1, -1).Day()
		boundary := target.AddDate(0, 0, min(from.Day(), last)-1)
		if !to.After(boundary) {
			return threshold.group
		}
	}
	return "month"
}

const ratingAnalyticsSQL = `
WITH menu AS (
    SELECT id, name, category_id, visible FROM dish
), selected AS (
    SELECT id, name, visible FROM menu WHERE ($4::bigint=0 OR category_id=$4) AND ($5::bigint=0 OR id=$5)
), ratings AS (
    SELECT r.id, r.dish_id, r.rating, r.body<>'' AS has_text,
        date_trunc($3, r.created_at AT TIME ZONE 'Europe/Moscow')::date AS period
    FROM review r JOIN selected d ON d.id=r.dish_id
    WHERE r.publication_state='published'
      AND r.created_at >= ($1::date::timestamp AT TIME ZONE 'Europe/Moscow')
      AND r.created_at < (($2::date+1)::timestamp AT TIME ZONE 'Europe/Moscow')
), sentiments AS (
    SELECT p.tone, p.demo FROM published_review_sentiment p JOIN ratings r ON r.id=p.review_id
), by_dish AS (
    SELECT d.id, d.name, d.visible, avg(r.rating)::float8 AS average_rating, count(r.rating) AS rating_count
    FROM selected d LEFT JOIN ratings r ON r.dish_id=d.id
    GROUP BY d.id,d.name,d.visible
), by_period AS (
    SELECT period, avg(rating)::float8 AS average_rating, count(*) AS rating_count
    FROM ratings GROUP BY period
), timeline AS (
    SELECT periods.start_at::date AS period, p.average_rating, coalesce(p.rating_count,0) AS rating_count
    FROM generate_series(
        date_trunc($3,$1::date::timestamp),
        date_trunc($3,$2::date::timestamp),
        ('1 ' || $3)::interval
    ) AS periods(start_at)
    LEFT JOIN by_period p ON p.period=periods.start_at::date
)
SELECT json_build_object(
    'average_rating', (SELECT avg(rating)::float8 FROM ratings),
    'rating_count', (SELECT count(*) FROM ratings),
    'text_review_count', (SELECT count(*) FROM ratings WHERE has_text),
    'analyzed_review_count', (SELECT count(*) FROM sentiments),
    'demo_review_count', (SELECT count(*) FROM sentiments WHERE demo),
    'dish_options', (SELECT coalesce(json_agg(menu ORDER BY name,id),'[]'::json) FROM menu),
    'dishes', (SELECT coalesce(json_agg(by_dish ORDER BY name,id),'[]'::json) FROM by_dish),
    'timeline', (SELECT json_agg(timeline ORDER BY period) FROM timeline),
    'group', $3::text,
    'tones', (SELECT coalesce(json_object_agg(tone,n),'{}'::json) FROM (
        SELECT tone,count(*) AS n FROM sentiments GROUP BY tone
    ) grouped)
)`
