package postgres

import (
	"context"
	"encoding/json"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"review-breaker/backend/internal/application"
)

type Store struct{ db *pgxpool.Pool }

func New(db *pgxpool.Pool) *Store { return &Store{db: db} }

type transaction struct {
	ctx context.Context
	tx  pgx.Tx
}

func (s *Store) InQuality(ctx context.Context, run func(application.QualityTx) error) error {
	return translate(pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error { return run(transaction{ctx, tx}) }))
}

func (s *Store) InCatalog(ctx context.Context, run func(application.CatalogTx) error) error {
	return translate(pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error { return run(transaction{ctx, tx}) }))
}

func (t transaction) Lock(table string, id int64, version int) (map[string]string, error) {
	return lockCatalog(t.ctx, t.tx, table, id, version)
}

func (t transaction) Audit(actor int64, action, table string, id int64, before map[string]string) error {
	return catalogEvent(t.ctx, t.tx, actor, action, table, id, before)
}

func (t transaction) Delete(actor int64, table string, id int64, before map[string]string) error {
	if _, err := t.tx.Exec(t.ctx, "DELETE FROM "+pgx.Identifier{table}.Sanitize()+" WHERE id=$1", id); err != nil {
		return err
	}
	return namedEvent(t.ctx, t.tx, actor, table+".delete", table, id, before["name"], before, nil)
}

func catalogSnapshot(ctx context.Context, tx pgx.Tx, table string, id int64, lock bool) (map[string]string, int, error) {
	// The handler chooses the table independently of request input.
	query := "SELECT to_jsonb(t)-'id'-'version',version FROM " + pgx.Identifier{table}.Sanitize() + " t WHERE id=$1"
	if lock {
		query += " FOR UPDATE"
	}
	var version int
	var raw map[string]json.RawMessage
	if err := tx.QueryRow(ctx, query, id).Scan(&raw, &version); err != nil {
		return nil, 0, err
	}
	values := make(map[string]string, len(raw))
	for key, data := range raw {
		var value string
		if string(data) != "null" && json.Unmarshal(data, &value) != nil {
			value = string(data)
		}
		values[key] = value
	}
	if table == "dish" {
		var aliases string
		if err := tx.QueryRow(ctx, "SELECT coalesce(string_agg(alias,', ' ORDER BY alias),'') FROM dish_alias WHERE dish_id=$1", id).Scan(&aliases); err != nil {
			return nil, 0, err
		}
		values["aliases"] = aliases
	}
	var field, linked string
	switch table {
	case "dish":
		field, linked = "recipe", "SELECT coalesce((SELECT recipe FROM recipe_summary WHERE dish_id=$1),'')"
	case "ingredient":
		field, linked = "allergens", "SELECT coalesce(string_agg(a.name,', ' ORDER BY a.name),'') FROM ingredient_allergen ia JOIN allergen a ON a.id=ia.allergen_id WHERE ia.ingredient_id=$1"
	case "quality_issue":
		field, linked = "reviews", "SELECT coalesce(string_agg(review_id::text || '@' || coalesce(confirmed_version::text,'?'),', ' ORDER BY review_id),'') FROM quality_issue_review WHERE issue_id=$1"
	}
	if linked != "" {
		var text string
		if err := tx.QueryRow(ctx, linked, id).Scan(&text); err != nil {
			return nil, 0, err
		}
		values[field] = text
	}
	return values, version, nil
}

func lockCatalog(ctx context.Context, tx pgx.Tx, table string, id int64, expected int) (map[string]string, error) {
	values, version, err := catalogSnapshot(ctx, tx, table, id, true)
	if err == nil && version != expected {
		return nil, application.ErrStale
	}
	return values, err
}

func catalogEvent(ctx context.Context, tx pgx.Tx, actor int64, action, table string, id int64, before map[string]string) error {
	after, _, err := catalogSnapshot(ctx, tx, table, id, false)
	if err != nil {
		return err
	}
	changes := fieldChanges(before, after)
	if len(changes) == 0 {
		return nil
	}
	details := make(map[string]string, len(changes))
	for field, change := range changes {
		details[field] = change.Before + " → " + change.After
	}
	return namedEvent(ctx, tx, actor, action, table, id, after["name"], details, changes)
}

type auditChange struct {
	Before string `json:"before"`
	After  string `json:"after"`
}

func fieldChanges(before, after map[string]string) map[string]auditChange {
	changes := map[string]auditChange{}
	for key, value := range after {
		if before[key] != value {
			changes[key] = auditChange{Before: before[key], After: value}
		}
	}
	return changes
}

func event(ctx context.Context, tx pgx.Tx, actor int64, action, kind string, id int64, details map[string]string) error {
	if details == nil {
		details = map[string]string{}
	}
	return namedEvent(ctx, tx, actor, action, kind, id, "", details, nil)
}

func namedEvent(ctx context.Context, tx pgx.Tx, actor int64, action, kind string, id int64, name string, details map[string]string, changes map[string]auditChange) error {
	_, err := tx.Exec(ctx, `INSERT INTO audit_event(actor_id,action,entity_type,entity_id,details,actor_name,entity_name,field_changes)
        SELECT u.id,$2,$3,$4,$5,u.display_name,coalesce(nullif($6,''),
          CASE $3
            WHEN 'visitor' THEN (SELECT display_name FROM app_user WHERE id=$4)
            WHEN 'review' THEN (SELECT d.name FROM review r JOIN dish d ON d.id=r.dish_id WHERE r.id=$4)
          END),$7
        FROM app_user u WHERE u.id=$1`, actor, action, kind, id, details, name, changes)
	return err
}
