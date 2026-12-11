package access

import (
	"io/fs"

	accessmigrations "github.com/Night565/backend_kit/modules/access/migrations"
)

func Migrations() fs.FS {
	return accessmigrations.FS
}
