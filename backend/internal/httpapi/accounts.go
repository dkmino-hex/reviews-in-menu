package httpapi

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"review-breaker/backend/internal/accounts"
)

const sessionCookie = "reviews_session"
const sessionLife = 24 * time.Hour

type user struct {
	ID    int64  `json:"id"`
	Login string `json:"login"`
	Name  string `json:"name"`
	Role  string `json:"role"`
}

func (s server) accountRoutes(m *http.ServeMux) {
	m.HandleFunc("POST /api/v1/auth/register", s.register)
	m.HandleFunc("POST /api/v1/auth/login", s.login)
	m.HandleFunc("POST /api/v1/auth/logout", s.logout)
	m.HandleFunc("GET /api/v1/me", s.me)
	m.HandleFunc("PATCH /api/v1/me", s.profile)
	m.HandleFunc("GET /api/v1/admin/visitors", s.visitors)
	m.HandleFunc("PATCH /api/v1/admin/visitors/{id}", s.block)
	m.HandleFunc("GET /api/v1/admin/audit", s.audit)
}

func sessionHash(r *http.Request) []byte {
	c, err := r.Cookie(sessionCookie)
	if err != nil || len(c.Value) != 43 {
		return nil
	}
	hash := sha256.Sum256([]byte(c.Value))
	return hash[:]
}

func (s server) cookie(w http.ResponseWriter, value string, maxAge int) {
	http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: value, Path: "/api/v1", HttpOnly: true, Secure: s.secure, SameSite: http.SameSiteLaxMode, MaxAge: maxAge})
}

func (s server) require(w http.ResponseWriter, r *http.Request, admin bool) (user, bool) {
	var u user
	hash := sessionHash(r)
	if hash == nil {
		fail(w, 401, "Войдите в аккаунт")
		return u, false
	}
	err := s.db.QueryRow(r.Context(), `SELECT u.id,u.login,u.display_name,u.role
        FROM app_session s JOIN app_user u ON u.id=s.user_id
        WHERE s.token_hash=$1 AND s.expires_at>now() AND NOT u.blocked`, hash).Scan(&u.ID, &u.Login, &u.Name, &u.Role)
	if errors.Is(err, pgx.ErrNoRows) {
		fail(w, 401, "Сеанс завершён")
		return u, false
	}
	if err != nil {
		internal(w, err)
		return u, false
	}
	if admin && u.Role != "admin" {
		fail(w, 403, "Доступно администратору")
		return u, false
	}
	return u, true
}

func (s server) register(w http.ResponseWriter, r *http.Request) {
	var in struct{ Login, Name, Password string }
	if !decode(w, r, &in) {
		return
	}
	in.Login, in.Name = accounts.Login(in.Login), clean(in.Name)
	if !accounts.Valid(in.Login, in.Name, in.Password) {
		fail(w, 400, "Логин: 3–64 латинских букв, цифр или подчёркиваний. Имя: до 80 символов. Пароль: от 8 символов, до 128 байт.")
		return
	}
	_, err := s.db.Exec(r.Context(), "INSERT INTO app_user (login,display_name,password_hash,role) VALUES ($1,$2,$3,'visitor')", in.Login, in.Name, accounts.Hash(in.Password))
	var pgerr *pgconn.PgError
	if errors.As(err, &pgerr) && pgerr.Code == "23505" {
		fail(w, 409, "Логин уже занят")
		return
	}
	if err != nil {
		internal(w, err)
		return
	}
	w.WriteHeader(201)
}

func (s server) login(w http.ResponseWriter, r *http.Request) {
	var in struct{ Login, Password string }
	if !decode(w, r, &in) {
		return
	}
	if len(in.Password) > 128 || len(in.Login) > 256 || strings.ContainsRune(in.Login, 0) {
		fail(w, 401, "Неверный логин или пароль")
		return
	}
	var u user
	var hash []byte
	var blocked bool
	ctx := r.Context()
	err := s.db.QueryRow(ctx, "SELECT id,login,display_name,role,password_hash,blocked FROM app_user WHERE login=$1", accounts.Login(in.Login)).
		Scan(&u.ID, &u.Login, &u.Name, &u.Role, &hash, &blocked)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		internal(w, err)
		return
	}
	if !accounts.Verify(in.Password, hash) {
		fail(w, 401, "Неверный логин или пароль")
		return
	}
	if blocked {
		fail(w, 403, "Аккаунт заблокирован")
		return
	}
	token, digest := newSessionToken()
	err = pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		var id int64
		if err := tx.QueryRow(ctx, "SELECT id FROM app_user WHERE id=$1 AND password_hash=$2 AND NOT blocked FOR UPDATE", u.ID, hash).Scan(&id); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "DELETE FROM app_session WHERE user_id=$1 AND expires_at<=now() OR token_hash=$2", u.ID, sessionHash(r)); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, "INSERT INTO app_session VALUES ($1,$2,$3)", digest[:], u.ID, time.Now().Add(sessionLife))
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		fail(w, 401, "Неверный логин или пароль")
		return
	}
	if err != nil {
		internal(w, err)
		return
	}
	s.cookie(w, token, int(sessionLife.Seconds()))
	reply(w, 200, u)
}

func newSessionToken() (string, [32]byte) {
	secret := make([]byte, 32)
	rand.Read(secret)
	token := base64.RawURLEncoding.EncodeToString(secret)
	return token, sha256.Sum256([]byte(token))
}

func (s server) logout(w http.ResponseWriter, r *http.Request) {
	if hash := sessionHash(r); hash != nil {
		if _, err := s.db.Exec(r.Context(), "DELETE FROM app_session WHERE token_hash=$1", hash); err != nil {
			internal(w, err)
			return
		}
	}
	s.cookie(w, "", -1)
	w.WriteHeader(204)
}

func (s server) me(w http.ResponseWriter, r *http.Request) {
	if u, ok := s.require(w, r, false); ok {
		reply(w, 200, u)
	}
}

var errPassword = errors.New("incorrect password")

func (s server) profile(w http.ResponseWriter, r *http.Request) {
	u, ok := s.require(w, r, false)
	if !ok {
		return
	}
	var in struct {
		Name            string
		CurrentPassword string
		NewPassword     string
	}
	if !decode(w, r, &in) {
		return
	}
	in.Name = clean(in.Name)
	if !accounts.ValidName(in.Name) || (in.NewPassword != "" && (!accounts.ValidPassword(in.NewPassword) || len(in.CurrentPassword) > 128)) {
		fail(w, 400, "Проверьте имя и длину пароля")
		return
	}
	ctx := r.Context()
	var token string
	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		var hash []byte
		if err := tx.QueryRow(ctx, "SELECT password_hash FROM app_user WHERE id=$1 AND NOT blocked FOR UPDATE", u.ID).Scan(&hash); err != nil {
			return err
		}
		var active bool
		if err := tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM app_session WHERE token_hash=$1 AND user_id=$2 AND expires_at>now())", sessionHash(r), u.ID).Scan(&active); err != nil {
			return err
		}
		if !active {
			return pgx.ErrNoRows
		}
		if in.NewPassword != "" {
			if !accounts.Verify(in.CurrentPassword, hash) {
				return errPassword
			}
			hash = accounts.Hash(in.NewPassword)
			if _, err := tx.Exec(ctx, "DELETE FROM app_session WHERE user_id=$1", u.ID); err != nil {
				return err
			}
			var digest [32]byte
			token, digest = newSessionToken()
			if _, err := tx.Exec(ctx, "INSERT INTO app_session VALUES($1,$2,$3)", digest[:], u.ID, time.Now().Add(sessionLife)); err != nil {
				return err
			}
		}
		_, err := tx.Exec(ctx, "UPDATE app_user SET display_name=$2,password_hash=$3 WHERE id=$1", u.ID, in.Name, hash)
		return err
	})
	if errors.Is(err, errPassword) {
		fail(w, 400, "Неверный текущий пароль")
		return
	}
	if errors.Is(err, pgx.ErrNoRows) {
		fail(w, 401, "Сеанс завершён")
		return
	}
	if err != nil {
		internal(w, err)
		return
	}
	if token != "" {
		s.cookie(w, token, int(sessionLife.Seconds()))
	}
	w.WriteHeader(204)
}

func (s server) visitors(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.require(w, r, true); !ok {
		return
	}
	type visitor struct {
		user
		Blocked bool `json:"blocked"`
		Version int  `json:"version"`
	}
	page, ok := pageNumber(w, r)
	if !ok {
		return
	}
	q := clean(r.URL.Query().Get("q"))
	status := r.URL.Query().Get("status")
	if (q != "" && !validText(q, 120)) || (status != "" && status != "blocked" && status != "active") {
		fail(w, 400, "Неверный фильтр посетителей")
		return
	}
	rows, err := s.db.Query(r.Context(), "SELECT id,login,display_name,role,blocked,version FROM app_user WHERE role='visitor' AND ($2='' OR blocked=($2='blocked')) AND ($3='' OR strpos(lower(login),lower($3))>0 OR strpos(lower(display_name),lower($3))>0) ORDER BY id DESC LIMIT 21 OFFSET $1", (page-1)*20, status, q)
	if err != nil {
		internal(w, err)
		return
	}
	result, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (visitor, error) {
		var v visitor
		err := row.Scan(&v.ID, &v.Login, &v.Name, &v.Role, &v.Blocked, &v.Version)
		return v, err
	})
	if err != nil {
		internal(w, err)
		return
	}
	pageReply(w, result)
}

type visitorState struct {
	Blocked bool `json:"blocked"`
	Version int  `json:"version"`
}

func (s server) block(w http.ResponseWriter, r *http.Request) {
	u, ok := s.require(w, r, true)
	if !ok {
		return
	}
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in struct {
		Blocked *bool
		Reason  string
		Version int
	}
	if !decode(w, r, &in) {
		return
	}
	in.Reason = clean(in.Reason)
	if in.Blocked == nil || (*in.Blocked && in.Reason == "") || (in.Reason != "" && !validText(in.Reason, 250)) || in.Version < 1 {
		fail(w, 400, "Укажите состояние и причину")
		return
	}
	ctx := r.Context()
	var current visitorState
	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, "SELECT blocked,version FROM app_user WHERE id=$1 AND role='visitor' FOR UPDATE", id).Scan(&current.Blocked, &current.Version); err != nil {
			return err
		}
		if current.Version != in.Version {
			return errStale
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
		return event(r, tx, u.ID, action, "visitor", id, map[string]string{"reason": in.Reason, "blocked": map[bool]string{true: "Активен → Заблокирован", false: "Заблокирован → Активен"}[*in.Blocked]})
	})
	if errors.Is(err, errStale) {
		reply(w, 409, map[string]any{"error": "Статус изменил другой администратор.", "code": "stale_version", "visitor": current})
		return
	}
	if errors.Is(err, pgx.ErrNoRows) {
		fail(w, 404, "Посетитель не найден")
		return
	}
	if err != nil {
		internal(w, err)
		return
	}
	w.WriteHeader(204)
}

func event(r *http.Request, tx pgx.Tx, actor int64, action, kind string, id int64, details map[string]string) error {
	if details == nil {
		details = map[string]string{}
	}
	return namedEvent(r, tx, actor, action, kind, id, "", details, nil)
}

func namedEvent(r *http.Request, tx pgx.Tx, actor int64, action, kind string, id int64, name string, details map[string]string, changes map[string]auditChange) error {
	_, err := tx.Exec(r.Context(), `INSERT INTO audit_event(actor_id,action,entity_type,entity_id,details,actor_name,entity_name,field_changes)
        SELECT u.id,$2,$3,$4,$5,u.display_name,coalesce(nullif($6,''),
          CASE $3
            WHEN 'visitor' THEN (SELECT display_name FROM app_user WHERE id=$4)
            WHEN 'review' THEN (SELECT d.name FROM review r JOIN dish d ON d.id=r.dish_id WHERE r.id=$4)
          END),$7
        FROM app_user u WHERE u.id=$1`, actor, action, kind, id, details, name, changes)
	return err
}

func (s server) audit(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.require(w, r, true); !ok {
		return
	}
	page, ok := pageNumber(w, r)
	if !ok {
		return
	}
	var since *time.Time
	if value := r.URL.Query().Get("since"); value != "" {
		parsed, err := time.Parse("2006-01-02", value)
		if err != nil {
			fail(w, 400, "Неверная дата")
			return
		}
		since = &parsed
	}
	rows, err := s.db.Query(r.Context(), `SELECT jsonb_build_object('id',id,'actor_id',actor_id,'action',action,
        'entity_type',entity_type,'entity_id',entity_id,'details',details,'created_at',created_at,
        'actor_name',actor_name,'entity_name',entity_name,'field_changes',field_changes)
        FROM audit_event WHERE ($2='' OR entity_type=$2) AND ($3::date IS NULL OR created_at >= ($3::date::timestamp AT TIME ZONE 'Europe/Moscow')) ORDER BY id DESC LIMIT 21 OFFSET $1`, (page-1)*20, r.URL.Query().Get("entity"), since)
	if err != nil {
		internal(w, err)
		return
	}
	result, err := pgx.CollectRows(rows, pgx.RowTo[json.RawMessage])
	if err != nil {
		internal(w, err)
		return
	}
	pageReply(w, result)
}
