package auth

import "testing"

func TestVerifiedEmail(t *testing.T) {
	yes, no := true, false
	for _, c := range []struct {
		verified *bool
		want     string
	}{{nil, "a@example.com"}, {&yes, "a@example.com"}, {&no, ""}} {
		if got := VerifiedEmail("a@example.com", c.verified); got != c.want {
			t.Errorf("verified %v: %q, want %q", c.verified, got, c.want)
		}
	}
}
