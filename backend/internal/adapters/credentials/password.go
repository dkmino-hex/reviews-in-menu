package credentials

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"golang.org/x/crypto/argon2"
)

type Passwords struct{}

var hashSlots = make(chan struct{}, 2)

func key(password string, salt []byte) []byte {
	hashSlots <- struct{}{}
	defer func() { <-hashSlots }()
	return argon2.IDKey([]byte(password), salt, 3, 64*1024, 4, 32)
}

func (Passwords) Hash(password string) []byte {
	salt := make([]byte, 16)
	rand.Read(salt)
	return append(salt, key(password, salt)...)
}

func (Passwords) Verify(password string, hash []byte) bool {
	valid := len(hash) == 48
	if !valid {
		hash = make([]byte, 48)
	}
	match := subtle.ConstantTimeCompare(key(password, hash[:16]), hash[16:]) == 1
	return valid && match
}

func (Passwords) Token() (string, [32]byte) {
	secret := make([]byte, 32)
	rand.Read(secret)
	token := base64.RawURLEncoding.EncodeToString(secret)
	return token, sha256.Sum256([]byte(token))
}
