// Perintah: go run ./cmd/migrate [up|down|status]
package main

import (
	"fmt"
	"os"

	"github.com/procura/procura/backend/internal/config"

	"github.com/procura/procura/backend/internal/platform/database"
)

func main() {
	config.LoadDotEnv()
	// MIGRATE_DATABASE_URL = role pemilik skema (berhak DDL); jika kosong dipakai DATABASE_URL (dev, satu role).
	url := os.Getenv("MIGRATE_DATABASE_URL")
	if url == "" {
		url = os.Getenv("DATABASE_URL")
	}
	if url == "" {
		fmt.Fprintln(os.Stderr, "MIGRATE_DATABASE_URL atau DATABASE_URL wajib diisi")
		os.Exit(1)
	}
	cmd := "up"
	if len(os.Args) > 1 {
		cmd = os.Args[1]
	}
	if err := database.Migrate(url, "migrations", cmd); err != nil {
		fmt.Fprintln(os.Stderr, "migrate:", err)
		os.Exit(1)
	}
}
