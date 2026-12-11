package content

import (
	"io/fs"

	contentmigrations "github.com/Night565/backend_kit/modules/content/migrations"
)

func Migrations() fs.FS {
	return contentmigrations.FS
}
