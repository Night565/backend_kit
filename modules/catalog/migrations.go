package catalog

import (
	"io/fs"

	catalogmigrations "github.com/Night565/backend_kit/modules/catalog/migrations"
)

func Migrations() fs.FS {
	return catalogmigrations.FS
}
