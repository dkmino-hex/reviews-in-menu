ALTER TABLE review
    DROP CONSTRAINT review_publication_state_check,
    ALTER COLUMN publication_state SET DEFAULT 'pending',
    ADD COLUMN resubmitted boolean NOT NULL DEFAULT false,
    ADD COLUMN submitted_at timestamptz NOT NULL DEFAULT now(),
    ADD CONSTRAINT review_publication_state_check
        CHECK (publication_state IN ('pending','published','hidden','archived','deleted','removed'));
DROP INDEX review_current_dish_author_idx;
CREATE UNIQUE INDEX review_current_dish_author_idx ON review (dish_id, author_id)
    WHERE publication_state IN ('pending','published','hidden','removed');
CREATE INDEX review_pending_idx ON review (submitted_at,id) WHERE publication_state='pending';
