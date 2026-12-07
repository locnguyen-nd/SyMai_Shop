package printing_test

import (
	"github.com/symaishop/symaishop/migrations"
)

func readMigration() (string, error) {
	b, err := migrations.FS.ReadFile("0200_printing.sql")
	return string(b), err
}
