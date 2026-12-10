ALTER TABLE audit_event
    ADD COLUMN actor_name text,
    ADD COLUMN entity_name text,
    ADD COLUMN field_changes jsonb;
