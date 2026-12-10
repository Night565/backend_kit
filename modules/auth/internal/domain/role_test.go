package domain

import (
	stderrors "errors"
	"testing"
)

func TestParseRole(t *testing.T) {
	tests := []struct {
		name    string
		raw     string
		want    Role
		wantErr error
	}{
		{name: "empty defaults to user", raw: "  ", want: RoleUser},
		{name: "user", raw: "user", want: RoleUser},
		{name: "admin with spaces and case", raw: " ADMIN ", want: RoleAdmin},
		{name: "invalid", raw: "owner", wantErr: ErrRoleInvalid},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			role, err := ParseRole(test.raw)
			if !stderrors.Is(err, test.wantErr) {
				t.Fatalf("error = %v, want %v", err, test.wantErr)
			}
			if role != test.want {
				t.Fatalf("role = %q, want %q", role, test.want)
			}
		})
	}
}

func TestRoleValid(t *testing.T) {
	if !RoleUser.Valid() || !RoleAdmin.Valid() {
		t.Fatal("known roles must be valid")
	}
	if Role("owner").Valid() {
		t.Fatal("unknown role must be invalid")
	}
}
