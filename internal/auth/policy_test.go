package auth

import (
	"fmt"
	"testing"
)

// Compare only the decision after the transaction has selected active roles
// and resolved the requested permission. Never reuse grants across requests.
func directDecision(roles []grantedRole, _ string) error {
	for _, r := range roles {
		if r.HasGrant || r.Code == "SUPER_ADMIN" {
			return nil
		}
	}
	return ErrForbidden
}

func TestGrantDecisions(t *testing.T) {
	for _, tc := range []struct {
		name  string
		roles []grantedRole
		want  error
	}{
		{"no roles", nil, ErrForbidden},
		{"disabled menu or missing grant", []grantedRole{{ID: 1, Code: "reader"}}, ErrForbidden},
		{"super admin", []grantedRole{{ID: 1, Code: "SUPER_ADMIN"}}, nil},
		{"one of several", []grantedRole{{ID: 1}, {ID: 2, HasGrant: true}, {ID: 3}}, nil},
		{"similar role code", []grantedRole{{ID: 1, Code: "super_admin"}}, ErrForbidden},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, decide := range []func([]grantedRole, string) error{enforceGrants, directDecision} {
				if got := decide(tc.roles, "system:user:list"); got != tc.want {
					t.Errorf("got %v, want %v", got, tc.want)
				}
			}
		})
	}
}

func BenchmarkGrantDecision(b *testing.B) {
	for _, n := range []int{1, 8, 32} {
		for _, allow := range []bool{false, true} {
			roles := make([]grantedRole, n)
			for i := range roles {
				roles[i].ID = int64(i + 1)
			}
			roles[n-1].HasGrant = allow
			want := ErrForbidden
			if allow {
				want = nil
			}
			for _, variant := range []struct {
				name   string
				decide func([]grantedRole, string) error
			}{
				{"casbin", enforceGrants}, {"direct", directDecision},
			} {
				b.Run(fmt.Sprintf("roles=%d/allow=%t/%s", n, allow, variant.name), func(b *testing.B) {
					b.ReportAllocs()
					for b.Loop() {
						if err := variant.decide(roles, "system:user:list"); err != want {
							b.Fatal("incorrect decision", err)
						}
					}
				})
			}
		}
	}
}
