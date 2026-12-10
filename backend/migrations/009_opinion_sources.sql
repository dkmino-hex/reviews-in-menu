ALTER TABLE review_opinion ADD COLUMN demo boolean NOT NULL DEFAULT false;
-- Before this migration the demo seeder was the only source of opinion annotations.
UPDATE review_opinion SET demo=true;
CREATE OR REPLACE VIEW published_review_opinion AS
SELECT r.id AS review_id,r.dish_id,r.created_at,o.label,o.tone,o.demo,r.author_id
FROM review_opinion o JOIN review r ON r.id=o.review_id
WHERE r.publication_state='published' AND r.body=o.source_body;
