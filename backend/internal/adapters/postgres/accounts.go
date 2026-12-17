package postgres

import (
	"context"
	"encoding/json"
	"time"

	"github.com/jackc/pgx/v5"

	"review-breaker/backend/internal/application"
)

func (s *Store) Session(ctx context.Context, session []byte) (application.User, error) {
	var u application.User
	err := s.db.QueryRow(ctx, `SELECT u.id,u.login,u.display_name,u.role
        FROM app_session s JOIN app_user u ON u.id=s.user_id
        WHERE s.token_hash=$1 AND s.expires_at>now() AND NOT u.blocked`, session).Scan(&u.ID, &u.Login, &u.Name, &u.Role)

	return u, translate(err)
}

func (s *Store) Register(ctx context.Context, login, name string, hash []byte, role string) error {
	_, err := s.db.Exec(ctx, "INSERT INTO app_user(login,display_name,password_hash,role) VALUES($1,$2,$3,$4)", login, name, hash, role)
	return translate(err)
}

func (s *Store) LoginInfo(ctx context.Context, login string) (application.User, []byte, bool, error) {
	var u application.User
	var hash []byte
	var blocked bool
	err := s.db.QueryRow(ctx, "SELECT id,login,display_name,role,password_hash,blocked FROM app_user WHERE login=$1", login).
		Scan(&u.ID, &u.Login, &u.Name, &u.Role, &hash, &blocked)

	return u, hash, blocked, translate(err)
}

func (s *Store) StartSession(ctx context.Context, userID int64, hash, session []byte, digest [32]byte) error {
	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		var id int64
		if err := tx.QueryRow(ctx, "SELECT id FROM app_user WHERE id=$1 AND password_hash=$2 AND NOT blocked FOR UPDATE", userID, hash).Scan(&id); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "DELETE FROM app_session WHERE user_id=$1 AND expires_at<=now() OR token_hash=$2", userID, session); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, "INSERT INTO app_session VALUES ($1,$2,$3)", digest[:], userID, time.Now().Add(application.SessionLife))
		return err
	})
	return translate(err)
}

func (s *Store) Logout(ctx context.Context, hash []byte) error {
	_, err := s.db.Exec(ctx, "DELETE FROM app_session WHERE token_hash=$1", hash)
	return err
}

func (s *Store) Profile(ctx context.Context, userID int64, session []byte, name string, change func([]byte) ([]byte, *[32]byte, error)) error {
	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		var hash []byte
		if err := tx.QueryRow(ctx, "SELECT password_hash FROM app_user WHERE id=$1 AND NOT blocked FOR UPDATE", userID).Scan(&hash); err != nil {
			return err
		}
		var active bool
		if err := tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM app_session WHERE token_hash=$1 AND user_id=$2 AND expires_at>now())", session, userID).Scan(&active); err != nil {
			return err
		}
		if !active {
			return pgx.ErrNoRows
		}
		hash, digest, err := change(hash)
		if err != nil {
			return err
		}
		if digest != nil {
			if _, err := tx.Exec(ctx, "DELETE FROM app_session WHERE user_id=$1", userID); err != nil {
				return err
			}

			if _, err := tx.Exec(ctx, "INSERT INTO app_session VALUES($1,$2,$3)", digest[:], userID, time.Now().Add(application.SessionLife)); err != nil {
				return err
			}
		}
		_, err = tx.Exec(ctx, "UPDATE app_user SET display_name=$2,password_hash=$3 WHERE id=$1", userID, name, hash)
		return err
	})
	return translate(err)
}

func (s *Store) Visitors(ctx context.Context, page int, status, q string) ([]application.Visitor, error) {
	rows, err := s.db.Query(ctx, "SELECT id,login,display_name,role,blocked,version FROM app_user WHERE role='visitor' AND ($2='' OR blocked=($2='blocked')) AND ($3='' OR strpos(lower(login),lower($3))>0 OR strpos(lower(display_name),lower($3))>0) ORDER BY id DESC LIMIT 21 OFFSET $1", (page-1)*20, status, q)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[application.Visitor])
}

func (s *Store) Block(ctx context.Context, userID, id int64, in application.BlockInput) (application.VisitorState, error) {
	var current application.VisitorState
	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, "SELECT blocked,version FROM app_user WHERE id=$1 AND role='visitor' FOR UPDATE", id).Scan(&current.Blocked, &current.Version); err != nil {
			return err
		}
		if current.Version != in.Version {
			return application.ErrStale
		}
		if current.Blocked == *in.Blocked {
			return nil
		}
		if _, err := tx.Exec(ctx, "UPDATE app_user SET blocked=$2,version=version+1 WHERE id=$1", id, *in.Blocked); err != nil {
			return err
		}
		action := "visitor.unblock"
		if *in.Blocked {
			action = "visitor.block"
			if _, err := tx.Exec(ctx, "DELETE FROM app_session WHERE user_id=$1", id); err != nil {
				return err
			}
		}
		return event(ctx, tx, userID, action, "visitor", id, map[string]string{"reason": in.Reason, "blocked": map[bool]string{true: "Активен → Заблокирован", false: "Заблокирован → Активен"}[*in.Blocked]})
	})
	return current, translate(err)
}

func (s *Store) AuditLog(ctx context.Context, page int, entity string, since *time.Time) ([]json.RawMessage, error) {
	rows, err := s.db.Query(ctx, `SELECT jsonb_build_object('id',id,'actor_id',actor_id,'action',action,
        'entity_type',entity_type,'entity_id',entity_id,'details',details,'created_at',created_at,
        'actor_name',actor_name,'entity_name',entity_name,'field_changes',field_changes)
        FROM audit_event WHERE ($2='' OR entity_type=$2) AND ($3::date IS NULL OR created_at >= ($3::date::timestamp AT TIME ZONE 'Europe/Moscow')) ORDER BY id DESC LIMIT 21 OFFSET $1`, (page-1)*20, entity, since)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[json.RawMessage])
}
