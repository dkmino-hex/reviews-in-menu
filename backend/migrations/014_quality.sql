CREATE TABLE quality_category (LIKE ingredient_category INCLUDING ALL);
CREATE TABLE quality_issue (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    dish_id bigint NOT NULL REFERENCES dish(id),
    category_id bigint NOT NULL REFERENCES quality_category(id),
    name text NOT NULL CHECK (char_length(btrim(name)) BETWEEN 1 AND 120),
    description text NOT NULL DEFAULT '',
    priority text NOT NULL CHECK (priority IN ('low','medium','high')),
    status text NOT NULL CHECK (status IN ('new','in_progress','resolved')),
    created_at timestamptz NOT NULL DEFAULT now(),
    resolved_at timestamptz,
    version integer NOT NULL DEFAULT 1,
    UNIQUE (id,dish_id),
    CHECK ((status='resolved') = (resolved_at IS NOT NULL))
);
ALTER TABLE review ADD UNIQUE (id,dish_id);
CREATE TABLE quality_issue_review (
    issue_id bigint NOT NULL,
    review_id bigint NOT NULL,
    dish_id bigint NOT NULL,
    PRIMARY KEY (issue_id,review_id),
    FOREIGN KEY (issue_id,dish_id) REFERENCES quality_issue(id,dish_id) ON DELETE CASCADE,
    FOREIGN KEY (review_id,dish_id) REFERENCES review(id,dish_id) ON DELETE CASCADE
);
CREATE INDEX quality_review_link ON quality_issue_review(review_id);
CREATE TABLE quality_action (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    issue_id bigint NOT NULL REFERENCES quality_issue(id),
    name text NOT NULL CHECK (char_length(btrim(name)) BETWEEN 1 AND 120),
    deadline date NOT NULL,
    status text NOT NULL CHECK (status IN ('planned','in_progress','done')),
    result text NOT NULL DEFAULT '',
    version integer NOT NULL DEFAULT 1,
    CHECK (status<>'done' OR btrim(result)<>'')
);
CREATE INDEX quality_action_issue ON quality_action(issue_id);
