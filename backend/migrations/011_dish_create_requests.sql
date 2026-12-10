CREATE TABLE dish_create_request (
    actor_id bigint NOT NULL REFERENCES app_user(id),
    request_key uuid NOT NULL,
    request_hash bytea NOT NULL,
    dish_id bigint,
    PRIMARY KEY (actor_id, request_key)
);
