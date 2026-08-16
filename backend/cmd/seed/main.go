package main

import (
	"context"
	"crypto/rand"
	"fmt"
	"os"

	"flowx/backend/pkg/platform/config"
	"flowx/backend/pkg/platform/database"
	"golang.org/x/crypto/argon2"
)

func main() {
	cfg, err := config.Load("control-api")
	if err != nil {
		panic(err)
	}
	password := os.Getenv("FLOWX_BOOTSTRAP_ADMIN_PASSWORD")
	if password == "" {
		panic("FLOWX_BOOTSTRAP_ADMIN_PASSWORD is required")
	}
	if cfg.Environment != "development" && len(password) < 12 {
		panic("FLOWX_BOOTSTRAP_ADMIN_PASSWORD must contain at least 12 characters")
	}
	db, err := database.OpenPostgres(context.Background(), cfg.PostgresDSN)
	if err != nil {
		panic(err)
	}
	defer db.Close()
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		panic(err)
	}
	hash := argon2.IDKey([]byte(password), salt, 3, 64*1024, 2, 32)
	_, err = db.Exec(context.Background(), `
		INSERT INTO fx_users(username, display_name, password_salt, password_hash, role_id)
		SELECT 'admin', '系统管理员', $1, $2, id FROM fx_roles WHERE code='admin'
		ON CONFLICT(username) DO UPDATE SET password_salt=EXCLUDED.password_salt, password_hash=EXCLUDED.password_hash, updated_at=now()`, salt, hash)
	if err != nil {
		panic(err)
	}
	fmt.Println("bootstrap admin is ready")
}
