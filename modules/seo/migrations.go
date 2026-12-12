package seo

import (
	"io/fs"

	seomigrations "github.com/Night565/backend_kit/modules/seo/migrations"
)

func Migrations() fs.FS {
	return seomigrations.FS
}
