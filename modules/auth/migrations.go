package auth

import (
	"io/fs"

	authmigrations "github.com/Night565/backend_kit/modules/auth/migrations"
)

func Migrations() fs.FS {
	return authmigrations.FS
}
