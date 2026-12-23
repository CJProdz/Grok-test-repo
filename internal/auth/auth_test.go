package auth

import "testing"

func TestHashAndCheckPassword(t *testing.T) {
	hash, err := HashPassword("correct-horse")
	if err != nil {
		t.Fatal(err)
	}
	if hash == "correct-horse" {
		t.Fatal("password was not hashed")
	}
	if !CheckPassword(hash, "correct-horse") {
		t.Fatal("expected password to match")
	}
	if CheckPassword(hash, "wrong-password") {
		t.Fatal("wrong password matched")
	}
}

func TestHashPasswordRejectsShortValues(t *testing.T) {
	if _, err := HashPassword("short"); err == nil {
		t.Fatal("expected error for short password")
	}
}

func TestLoginRateLimit(t *testing.T) {
	store := NewStore()
	ip := "203.0.113.10"
	for i := 0; i < 5; i++ {
		if !store.AllowLogin(ip) {
			t.Fatalf("attempt %d should be allowed", i+1)
		}
		store.RecordLoginFailure(ip)
	}
	if store.AllowLogin(ip) {
		t.Fatal("expected rate limit after 5 failures")
	}
	store.ClearLoginFailures(ip)
	if !store.AllowLogin(ip) {
		t.Fatal("expected login to be allowed after clearing failures")
	}
}
