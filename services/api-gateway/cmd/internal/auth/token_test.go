package auth

import (
	"testing"
	"time"
)

func TestTokenIssueAndParse(t *testing.T) {
	m := NewTokenManager("super-secret-key-123", time.Hour)
	token, err := m.Issue(42)
	if err != nil {
		t.Fatalf("Issue: %v", err)
	}
	id, err := m.Parse(token)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if id != 42 {
		t.Fatalf("id = %d, want 42", id)
	}
}

func TestTokenExpired(t *testing.T) {
	m := NewTokenManager("super-secret-key-123", time.Minute)
	now := time.Unix(1_700_000_000, 0)
	m.now = func() time.Time { return now }

	token, err := m.Issue(7)
	if err != nil {
		t.Fatalf("Issue: %v", err)
	}

	m.now = func() time.Time { return now.Add(2 * time.Minute) }
	if _, err := m.Parse(token); err == nil {
		t.Fatal("просроченный токен должен быть отклонён")
	}
}

func TestTokenTampered(t *testing.T) {
	m := NewTokenManager("super-secret-key-123", time.Hour)
	token, _ := m.Issue(1)
	if _, err := m.Parse(token + "x"); err == nil {
		t.Fatal("подделанный токен должен быть отклонён")
	}
	other := NewTokenManager("another-secret-key-456", time.Hour)
	token2, _ := other.Issue(1)
	if _, err := m.Parse(token2); err == nil {
		t.Fatal("токен с чужим секретом должен быть отклонён")
	}
}

func TestTokenEmpty(t *testing.T) {
	m := NewTokenManager("super-secret-key-123", time.Hour)
	if _, err := m.Parse(""); err == nil {
		t.Fatal("пустой токен должен быть отклонён")
	}
}
