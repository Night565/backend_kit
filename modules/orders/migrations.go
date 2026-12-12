package orders

import (
	"io/fs"

	ordersmigrations "github.com/Night565/backend_kit/modules/orders/migrations"
)

func Migrations() fs.FS {
	return ordersmigrations.FS
}
