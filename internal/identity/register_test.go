package identity

import (
	"context"
	"testing"
)

func TestRegisterRejectsInvalidInput(t *testing.T) {
	store := NewStore(nil)
	cases := []struct {
		name        string
		email       string
		password    string
		displayName string
	}{
		{"missing email", "", "password123", "用户"},
		{"invalid email", "not-an-email", "password123", "用户"},
		{"short password", "user@demo.test", "1234567", "用户"},
		{"missing display name", "user@demo.test", "password123", ""},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			if _, err := store.Register(context.Background(), testCase.email, testCase.password, testCase.displayName); err == nil {
				t.Fatalf("expected error for %+v", testCase)
			}
		})
	}
}

func TestListOrganizationSeatsRejectsInvalidSeatType(t *testing.T) {
	store := NewStore(nil)
	if _, err := store.ListOrganizationSeats(context.Background(), 1, "invalid"); err != ErrInvalidSeatType {
		t.Fatalf("expected ErrInvalidSeatType, got %v", err)
	}
}
