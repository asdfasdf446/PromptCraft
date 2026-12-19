package auth

import (
	"testing"
	"time"
)

func TestIdentity(t *testing.T) {
	secret := []byte("unit-test-only")
	for _, tc := range []struct {
		uid, role string
		ttl       time.Duration
		valid     bool
	}{
		{"a", "guest", time.Hour, true}, {"b", "user", time.Hour, true}, {"", "guest", time.Hour, false}, {"a", "owner", time.Hour, false}, {"a", "guest", -time.Hour, false},
	} {
		token, err := IssueToken(tc.uid, tc.role, tc.ttl, secret)
		if err != nil {
			t.Fatal(err)
		}
		c, err := ValidateClaims(token, secret)
		if tc.valid != (err == nil) || (err == nil && (c.UID != tc.uid || c.Role != tc.role)) {
			t.Fatal(tc, err)
		}
		if _, err = ValidateClaims(token, []byte("different-instance")); err == nil {
			t.Fatal("accepted token from different instance")
		}
	}
}
