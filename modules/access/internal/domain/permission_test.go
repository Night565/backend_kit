package domain

import (
	stderrors "errors"
	"strings"
	"testing"
)

func TestNewPermission(t *testing.T) {
	tests := []struct {
		name    string
		raw     string
		want    Permission
		wantErr error
	}{
		{name: "valid", raw: "content.article.read", want: Permission("content.article.read")},
		{name: "normalizes", raw: "  Content.Article.Read  ", want: Permission("content.article.read")},
		{name: "three segments", raw: "forms.submission.export.csv", want: Permission("forms.submission.export.csv")},
		{name: "empty", raw: " ", wantErr: ErrPermissionRequired},
		{name: "single segment", raw: "admin", wantErr: ErrPermissionInvalid},
		{name: "empty segment", raw: "content..read", wantErr: ErrPermissionInvalid},
		{name: "uppercase inside segment", raw: "content.Article.read", want: Permission("content.article.read")},
		{name: "dash", raw: "content.article-read", wantErr: ErrPermissionInvalid},
		{name: "leading digit", raw: "1content.article.read", wantErr: ErrPermissionInvalid},
		{name: "trailing dot", raw: "content.article.", wantErr: ErrPermissionInvalid},
		{name: "too long", raw: "content." + strings.Repeat("a", MaxPermissionLength), wantErr: ErrPermissionTooLong},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			permission, err := NewPermission(test.raw)
			if !stderrors.Is(err, test.wantErr) {
				t.Fatalf("error = %v, want %v", err, test.wantErr)
			}
			if test.wantErr == nil && permission != test.want {
				t.Fatalf("permission = %q, want %q", permission, test.want)
			}
		})
	}
}

func TestParsePermissions(t *testing.T) {
	permissions, err := ParsePermissions([]string{"media.asset.upload", "content.article.read", "content.article.read"})
	if !stderrors.Is(err, ErrPermissionDuplicate) {
		t.Fatalf("error = %v, want duplicate", err)
	}
	if permissions != nil {
		t.Fatalf("permissions = %v, want nil", permissions)
	}

	permissions, err = ParsePermissions([]string{"media.asset.upload", "content.article.read"})
	if err != nil {
		t.Fatalf("ParsePermissions() error = %v", err)
	}
	if len(permissions) != 2 || permissions[0] != "content.article.read" || permissions[1] != "media.asset.upload" {
		t.Fatalf("permissions = %v, want sorted", permissions)
	}

	tooMany := make([]string, MaxPermissions+1)
	for i := range tooMany {
		tooMany[i] = "content.item" + string(rune('a'+i%26)) + ".read"
	}
	if _, err := ParsePermissions(tooMany); !stderrors.Is(err, ErrPermissionTooMany) {
		t.Fatalf("error = %v, want too many", err)
	}
}

func FuzzNewPermission(f *testing.F) {
	for _, seed := range []string{"content.article.read", "", "admin", "Content.Article.Read", "content..read", "content.article-read"} {
		f.Add(seed)
	}

	f.Fuzz(func(t *testing.T, raw string) {
		permission, err := NewPermission(raw)
		if err != nil {
			return
		}
		if !permission.Valid() {
			t.Fatalf("accepted permission is not valid: %q", permission)
		}
		if permission.String() != strings.ToLower(strings.TrimSpace(raw)) {
			t.Fatalf("permission = %q, want normalized input", permission)
		}
	})
}
