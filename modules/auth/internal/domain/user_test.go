package domain

import "testing"

func TestUserStatus(t *testing.T) {
	if !UserStatusActive.Valid() || !UserStatusDisabled.Valid() {
		t.Fatal("known statuses must be valid")
	}
	if UserStatus("locked").Valid() {
		t.Fatal("unknown status must be invalid")
	}
	if !UserStatusActive.CanAuthenticate() {
		t.Fatal("active user must authenticate")
	}
	if UserStatusDisabled.CanAuthenticate() {
		t.Fatal("disabled user must not authenticate")
	}
}
