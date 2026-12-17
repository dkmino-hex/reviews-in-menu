ALTER TABLE quality_action
    ADD COLUMN completed_at timestamptz,
    ADD COLUMN completed_by bigint REFERENCES app_user(id);
WITH last_event AS (
    SELECT DISTINCT ON (entity_id) entity_id, actor_id, created_at, field_changes
    FROM audit_event WHERE entity_type='quality_action' AND field_changes ? 'status'
    ORDER BY entity_id, id DESC
)
UPDATE quality_action a SET completed_at=e.created_at, completed_by=e.actor_id
FROM last_event e WHERE a.id=e.entity_id AND a.status='done'
AND e.field_changes->'status'->>'after'='done';

ALTER TABLE quality_issue ADD COLUMN ever_resolved boolean NOT NULL DEFAULT false;
UPDATE quality_issue q SET ever_resolved=true WHERE status='resolved' OR EXISTS (
    SELECT FROM audit_event e WHERE e.entity_type='quality_issue' AND e.entity_id=q.id
      AND 'resolved' IN (e.field_changes->'status'->>'before',e.field_changes->'status'->>'after')
);
ALTER TABLE review ADD COLUMN content_version integer NOT NULL DEFAULT 1;
-- A historical association has no verified revision.
ALTER TABLE quality_issue_review ADD COLUMN confirmed_version integer;
CREATE INDEX review_published_by_dish_time ON review(dish_id,created_at) INCLUDE(rating)
    WHERE publication_state='published';
