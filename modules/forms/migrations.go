package forms

import (
	"io/fs"

	formsmigrations "github.com/Night565/backend_kit/modules/forms/migrations"
)

func Migrations() fs.FS {
	return formsmigrations.FS
}
