package media

import (
	"io/fs"

	mediamigrations "github.com/Night565/backend_kit/modules/media/migrations"
)

func Migrations() fs.FS {
	return mediamigrations.FS
}
