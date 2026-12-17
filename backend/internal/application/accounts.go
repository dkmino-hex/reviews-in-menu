package application

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"review-breaker/backend/internal/domain"
)

const SessionLife = 24 * time.Hour

type User struct {
	ID    int64  `json:"id"`
	Login string `json:"login"`
	Name  string `json:"name"`
	Role  string `json:"role"`
}

type Visitor struct {
	User
	Blocked bool `json:"blocked"`
	Version int  `json:"version"`
}

type VisitorState struct {
	Blocked bool `json:"blocked"`
	Version int  `json:"version"`
}

type BlockInput struct {
	Blocked *bool
	Reason  string
	Version int
}

type Profile struct{ Name, CurrentPassword, NewPassword string }

type Credentials interface {
	Hash(string) []byte
	Verify(string, []byte) bool
	Token() (string, [32]byte)
}

type AccountsStore interface {
	Session(context.Context, []byte) (User, error)
	Register(context.Context, string, string, []byte, string) error
	LoginInfo(context.Context, string) (User, []byte, bool, error)
	StartSession(context.Context, int64, []byte, []byte, [32]byte) error
	Logout(context.Context, []byte) error
	Profile(context.Context, int64, []byte, string, func([]byte) ([]byte, *[32]byte, error)) error
	Visitors(context.Context, int, string, string) ([]Visitor, error)
	Block(context.Context, int64, int64, BlockInput) (VisitorState, error)
	AuditLog(context.Context, int, string, *time.Time) ([]json.RawMessage, error)
}

type Accounts struct {
	AccountsStore
	Passwords Credentials
}

var ErrPassword = errors.New("incorrect password")
var ErrBlocked = errors.New("blocked")

func (s Accounts) Create(ctx context.Context, login, name, pw, role string) error {
	login = domain.Login(login)
	name = strings.TrimSpace(name)
	if !domain.Valid(login, name, pw) {
		return domain.Invalid("Проверьте логин, имя и пароль (не менее 8 символов)")
	}
	return s.Register(ctx, login, name, s.Passwords.Hash(pw), role)
}

func (s Accounts) Login(ctx context.Context, login, pw string, session []byte) (User, string, error) {
	u, hash, blocked, err := s.LoginInfo(ctx, domain.Login(login))
	if err != nil && !errors.Is(err, ErrMissing) {
		return User{}, "", err
	}
	if !s.Passwords.Verify(pw, hash) {
		return User{}, "", ErrPassword
	}
	if blocked {
		return User{}, "", ErrBlocked
	}
	token, digest := s.Passwords.Token()
	err = s.StartSession(ctx, u.ID, hash, session, digest)
	return u, token, err
}

func (s Accounts) Update(ctx context.Context, userID int64, session []byte, in Profile) (string, error) {
	var token string
	err := s.Profile(ctx, userID, session, in.Name, func(hash []byte) ([]byte, *[32]byte, error) {
		if in.NewPassword == "" {
			return hash, nil, nil
		}
		if !s.Passwords.Verify(in.CurrentPassword, hash) {
			return nil, nil, ErrPassword
		}
		var digest [32]byte
		token, digest = s.Passwords.Token()
		return s.Passwords.Hash(in.NewPassword), &digest, nil
	})
	return token, err
}
