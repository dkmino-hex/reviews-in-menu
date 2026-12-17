package httpapi

import (
	"crypto/sha256"
	"errors"
	"net/http"
	"strings"
	"time"

	"review-breaker/backend/internal/application"
	"review-breaker/backend/internal/domain"
)

const sessionCookie = "reviews_session"

type user = application.User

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
	u, err := s.accounts.Session(r.Context(), hash)
	if errors.Is(err, application.ErrMissing) {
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
	err := s.accounts.Create(r.Context(), in.Login, in.Name, in.Password, "visitor")
	var invalid domain.Invalid
	if errors.As(err, &invalid) {
		fail(w, 400, string(invalid))
		return
	}
	if errors.Is(err, application.ErrDuplicate) {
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
	u, token, err := s.accounts.Login(r.Context(), in.Login, in.Password, sessionHash(r))
	if errors.Is(err, application.ErrPassword) {
		fail(w, 401, "Неверный логин или пароль")
		return
	}
	if errors.Is(err, application.ErrBlocked) {
		fail(w, 403, "Аккаунт заблокирован")
		return
	}

	if errors.Is(err, application.ErrMissing) {
		fail(w, 401, "Неверный логин или пароль")
		return
	}
	if err != nil {
		internal(w, err)
		return
	}
	s.cookie(w, token, int(application.SessionLife.Seconds()))
	reply(w, 200, u)
}

func (s server) logout(w http.ResponseWriter, r *http.Request) {
	if hash := sessionHash(r); hash != nil {
		if err := s.accounts.Logout(r.Context(), hash); err != nil {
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

func (s server) profile(w http.ResponseWriter, r *http.Request) {
	u, ok := s.require(w, r, false)
	if !ok {
		return
	}
	var in application.Profile
	if !decode(w, r, &in) {
		return
	}
	in.Name = clean(in.Name)
	if !domain.ValidName(in.Name) || (in.NewPassword != "" && (!domain.ValidPassword(in.NewPassword) || len(in.CurrentPassword) > 128)) {
		fail(w, 400, "Проверьте имя и длину пароля")
		return
	}
	token, err := s.accounts.Update(r.Context(), u.ID, sessionHash(r), in)
	if errors.Is(err, application.ErrPassword) {
		fail(w, 400, "Неверный текущий пароль")
		return
	}
	if errors.Is(err, application.ErrMissing) {
		fail(w, 401, "Сеанс завершён")
		return
	}
	if err != nil {
		internal(w, err)
		return
	}
	if token != "" {
		s.cookie(w, token, int(application.SessionLife.Seconds()))
	}
	w.WriteHeader(204)
}

func (s server) visitors(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.require(w, r, true); !ok {
		return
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
	result, err := s.accounts.Visitors(r.Context(), page, status, q)
	if err != nil {
		internal(w, err)
		return
	}
	pageReply(w, result)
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
	var in application.BlockInput
	if !decode(w, r, &in) {
		return
	}
	in.Reason = clean(in.Reason)
	if in.Blocked == nil || (*in.Blocked && in.Reason == "") || (in.Reason != "" && !validText(in.Reason, 250)) || in.Version < 1 {
		fail(w, 400, "Укажите состояние и причину")
		return
	}
	current, err := s.accounts.Block(r.Context(), u.ID, id, in)
	if errors.Is(err, application.ErrStale) {
		reply(w, 409, map[string]any{"error": "Статус изменил другой администратор.", "code": "stale_version", "visitor": current})
		return
	}
	if errors.Is(err, application.ErrMissing) {
		fail(w, 404, "Посетитель не найден")
		return
	}
	if err != nil {
		internal(w, err)
		return
	}
	w.WriteHeader(204)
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
	result, err := s.accounts.AuditLog(r.Context(), page, r.URL.Query().Get("entity"), since)
	if err != nil {
		internal(w, err)
		return
	}
	pageReply(w, result)
}
