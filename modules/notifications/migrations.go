package notifications

import (
	"io/fs"

	notificationsmigrations "github.com/Night565/backend_kit/modules/notifications/migrations"
)

func Migrations() fs.FS {
	return notificationsmigrations.FS
}
