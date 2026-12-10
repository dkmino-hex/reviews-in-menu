CREATE OR REPLACE VIEW published_review_sentiment AS
WITH sentiment AS (
    SELECT review_id,dish_id,created_at,bool_and(demo) AS demo,
        coalesce(bool_or(tone='positive') FILTER (WHERE NOT demo), bool_or(tone='positive')) AS positive,
        coalesce(bool_or(tone='negative') FILTER (WHERE NOT demo), bool_or(tone='negative')) AS negative
    FROM published_review_opinion GROUP BY review_id,dish_id,created_at
)
SELECT review_id,dish_id,created_at,
    CASE
        WHEN positive AND negative THEN 'mixed'
        WHEN positive THEN 'positive'
        WHEN negative THEN 'negative'
        ELSE 'neutral'
    END AS tone,
    demo
FROM sentiment;
