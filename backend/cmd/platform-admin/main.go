// CLI bootstrap akun Platform Admin (Superadmin).
// Contoh: go run ./cmd/platform-admin --email admin@procura.id --name "Super Admin" --password "password-super-aman-123"
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/procura/procura/backend/internal/config"
	"github.com/procura/procura/backend/internal/modules/platformadmin"
	"github.com/procura/procura/backend/internal/platform/auth"
	"github.com/procura/procura/backend/internal/platform/database"
)

func main() {
	email := flag.String("email", "", "email operator platform admin")
	name := flag.String("name", "", "nama lengkap operator")
	password := flag.String("password", "", "password minimal 12 karakter")
	flag.Parse()

	if *email == "" || *name == "" || *password == "" {
		fmt.Fprintln(os.Stderr, "penggunaan: platform-admin --email <email> --name <nama> --password <password>")
		os.Exit(1)
	}

	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintln(os.Stderr, "config:", err)
		os.Exit(1)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	pool, err := database.NewPool(ctx, cfg.DatabaseURL)
	if err != nil {
		fmt.Fprintln(os.Stderr, "db:", err)
		os.Exit(1)
	}
	defer pool.Close()

	svc := platformadmin.NewService(pool, auth.NewPlatformTokenIssuer(cfg.JWTSecret, 10*time.Minute))
	prof, err := svc.CreateAdmin(ctx, *email, *password, *name)
	if err != nil {
		fmt.Fprintln(os.Stderr, "create admin:", err)
		os.Exit(1)
	}
	fmt.Printf("Platform admin berhasil dibuat: %s (%s) id=%s\n", prof.FullName, prof.Email, prof.ID)
}
