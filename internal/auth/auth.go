package auth

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"fmt"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/argon2"
)

const (
	MinPasswordLength = 8
	sessionTTL        = 24 * time.Hour
	maxLoginFailures  = 5
	loginWindow       = 15 * time.Minute

	argonTime    = 1
	argonMemory  = 64 * 1024
	argonThreads = 4
	argonKeyLen  = 32
	argonSaltLen = 16
)

type Session struct {
	CSRF      string
	ExpiresAt time.Time
}

type Store struct {
	mu       sync.Mutex
	sessions map[string]Session
	failures map[string][]time.Time
}

func NewStore() *Store {
	return &Store{
		sessions: map[string]Session{},
		failures: map[string][]time.Time{},
	}
}

func HashPassword(password string) (string, error) {
	if len(password) < MinPasswordLength {
		return "", fmt.Errorf("password must be at least %d characters", MinPasswordLength)
	}
	salt := make([]byte, argonSaltLen)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	hash := argon2.IDKey([]byte(password), salt, argonTime, argonMemory, argonThreads, argonKeyLen)
	return fmt.Sprintf("$argon2id$v=19$m=%d,t=%d,p=%d$%s$%s",
		argonMemory, argonTime, argonThreads,
		base64.RawStdEncoding.EncodeToString(salt),
		base64.RawStdEncoding.EncodeToString(hash),
	), nil
}

func CheckPassword(encoded, password string) bool {
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[1] != "argon2id" {
		return false
	}
	var memory, timeCost uint32
	var threads uint8
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &memory, &timeCost, &threads); err != nil {
		return false
	}
	salt, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil {
		return false
	}
	want, err := base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil {
		return false
	}
	got := argon2.IDKey([]byte(password), salt, timeCost, memory, threads, uint32(len(want)))
	return subtle.ConstantTimeCompare(got, want) == 1
}

func RandomToken() (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}

func (s *Store) Create() (id string, session Session, err error) {
	id, err = RandomToken()
	if err != nil {
		return "", Session{}, err
	}
	csrf, err := RandomToken()
	if err != nil {
		return "", Session{}, err
	}
	session = Session{CSRF: csrf, ExpiresAt: time.Now().Add(sessionTTL)}
	s.mu.Lock()
	s.sessions[id] = session
	s.mu.Unlock()
	return id, session, nil
}

func (s *Store) Get(id string) (Session, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	session, ok := s.sessions[id]
	if !ok {
		return Session{}, false
	}
	if time.Now().After(session.ExpiresAt) {
		delete(s.sessions, id)
		return Session{}, false
	}
	return session, true
}

func (s *Store) Delete(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.sessions, id)
}

func (s *Store) AllowLogin(ip string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.pruneLocked(ip)
	return len(s.failures[ip]) < maxLoginFailures
}

func (s *Store) RecordLoginFailure(ip string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.pruneLocked(ip)
	s.failures[ip] = append(s.failures[ip], time.Now())
}

func (s *Store) ClearLoginFailures(ip string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.failures, ip)
}

func (s *Store) pruneLocked(ip string) {
	cutoff := time.Now().Add(-loginWindow)
	kept := s.failures[ip][:0]
	for _, at := range s.failures[ip] {
		if at.After(cutoff) {
			kept = append(kept, at)
		}
	}
	if len(kept) == 0 {
		delete(s.failures, ip)
		return
	}
	s.failures[ip] = kept
}
