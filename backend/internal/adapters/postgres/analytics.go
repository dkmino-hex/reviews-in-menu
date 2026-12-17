package postgres

import (
	"context"
	"encoding/json"
	"time"
)

func (s *Store) PhotoVisible(ctx context.Context, key string, hash []byte) (bool, error) {
	var active bool
	err := s.db.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM dish WHERE image_key=$1 AND (visible OR EXISTS (SELECT 1 FROM app_session s JOIN app_user u ON u.id=s.user_id WHERE s.token_hash=$2 AND s.expires_at>now() AND u.role='admin' AND NOT u.blocked)))", key, hash).Scan(&active)
	return active, err
}

func (s *Store) Ratings(ctx context.Context, from, to time.Time, group string, category, dish int64) (json.RawMessage, error) {
	return s.raw(ctx, ratingAnalyticsSQL, from, to, group, category, dish)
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
