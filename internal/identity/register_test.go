package identity

import (
	"context"
	"testing"
)

func TestRegisterRejectsInvalidInput(t *testing.T) {
	store := NewStore(nil)
	cases := []struct {
		name    string
		options RegisterOptions
	}{
		{"missing phone", RegisterOptions{Code: "123456"}},
		{"invalid phone", RegisterOptions{Phone: "12345", Code: "123456"}},
		{"non-numeric phone", RegisterOptions{Phone: "1380013800a", Code: "123456"}},
		{"short code", RegisterOptions{Phone: "13800138000", Code: "12345"}},
		{"non-numeric code", RegisterOptions{Phone: "13800138000", Code: "12ab56"}},
		{"invalid email", RegisterOptions{Phone: "13800138000", Code: "123456", Email: "not-an-email"}},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			if _, err := store.Register(context.Background(), testCase.options); err == nil {
				t.Fatalf("expected error for %+v", testCase.options)
			}
		})
	}
}

func TestLoginByPhoneRejectsInvalidInput(t *testing.T) {
	store := NewStore(nil)
	if _, _, err := store.LoginByPhone(context.Background(), "12345", "123456", 0); err != ErrInvalidCredentials {
		t.Fatalf("expected ErrInvalidCredentials for invalid phone, got %v", err)
	}
	if _, _, err := store.LoginByPhone(context.Background(), "13800138000", "12345", 0); err != ErrInvalidCredentials {
		t.Fatalf("expected ErrInvalidCredentials for invalid code, got %v", err)
	}
}

func TestListOrganizationSeatsRejectsInvalidSeatType(t *testing.T) {
	store := NewStore(nil)
	if _, err := store.ListOrganizationSeats(context.Background(), 1, "invalid"); err != ErrInvalidSeatType {
		t.Fatalf("expected ErrInvalidSeatType, got %v", err)
	}
}

func TestNormalizePhone(t *testing.T) {
	if _, err := normalizePhone(" 13800138000 "); err != nil {
		t.Fatalf("expected trimmed phone to be valid, got %v", err)
	}
	if _, err := normalizePhone("23800138000"); err != ErrInvalidPhone {
		t.Fatalf("expected ErrInvalidPhone for phone not starting with 1, got %v", err)
	}
}
