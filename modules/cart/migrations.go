package cart

import (
	"io/fs"

	cartmigrations "github.com/Night565/backend_kit/modules/cart/migrations"
)

func Migrations() fs.FS {
	return cartmigrations.FS
}
