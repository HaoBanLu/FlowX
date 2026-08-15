package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"flowx/backend/pkg/platform/database"
	"fmt"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"log/slog"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))
	dsn := os.Getenv("FLOWX_POSTGRES_DSN")
	db, err := database.OpenPostgres(context.Background(), dsn)
	if err != nil {
		panic(err)
	}
	defer db.Close()
	dir := os.Getenv("FLOWX_BACKUP_DIR")
	if dir == "" {
		dir = "/backups"
	}
	_ = os.MkdirAll(dir, 0700)
	for {
		run(context.Background(), db, dsn, dir)
		runRestore(context.Background(), db, dsn, dir)
		time.Sleep(10 * time.Second)
	}
}
func run(ctx context.Context, db *pgxpool.Pool, dsn, dir string) {
	verifyUploaded(ctx, db, dir)
	if envName() == "production" {
		loc, _ := time.LoadLocation("Asia/Shanghai")
		now := time.Now().In(loc)
		if now.Hour() >= 2 {
			scheduled := uuid.New()
			_, _ = db.Exec(ctx, `INSERT INTO fx_backup_sets(id,environment,source_type,backup_type,engine_version,object_key,status)SELECT $1,'production','postgres','scheduled','postgres-18',$2,'queued' WHERE NOT EXISTS(SELECT 1 FROM fx_backup_sets WHERE environment='production' AND source_type='postgres' AND backup_type='scheduled' AND created_at>=date_trunc('day',now() AT TIME ZONE 'Asia/Shanghai') AT TIME ZONE 'Asia/Shanghai')`, scheduled, scheduled.String()+".dump")
		}
	}
	var id uuid.UUID
	var key string
	if db.QueryRow(ctx, `UPDATE fx_backup_sets SET status='running' WHERE id=(SELECT id FROM fx_backup_sets WHERE status='queued' AND source_type='postgres' ORDER BY created_at FOR UPDATE SKIP LOCKED LIMIT 1)RETURNING id,object_key`).Scan(&id, &key) != nil {
		return
	}
	path := filepath.Join(dir, filepath.Base(key))
	cmd := exec.CommandContext(ctx, "pg_dump", "--dbname", dsn, "--format=custom", "--compress=6", "--file", path)
	out, err := cmd.CombinedOutput()
	if err != nil {
		_, _ = db.Exec(ctx, `UPDATE fx_backup_sets SET status='failed',completed_at=now()WHERE id=$1`, id)
		slog.Error("backup failed", "id", id, "error", err, "output", string(out))
		return
	}
	if out, err = exec.CommandContext(ctx, "pg_restore", "--list", path).CombinedOutput(); err != nil {
		_ = os.Remove(path)
		_, _ = db.Exec(ctx, `UPDATE fx_backup_sets SET status='failed',completed_at=now()WHERE id=$1`, id)
		slog.Error("backup verification failed", "id", id, "error", err, "output", string(out))
		return
	}
	f, err := os.Open(path)
	if err != nil {
		return
	}
	h := sha256.New()
	size, _ := f.WriteTo(h)
	_ = f.Close()
	_, _ = db.Exec(ctx, `UPDATE fx_backup_sets SET status='completed',size_bytes=$2,sha256=$3,verified_at=now(),completed_at=now()WHERE id=$1`, id, size, hex.EncodeToString(h.Sum(nil)))
	rows, _ := db.Query(ctx, `UPDATE fx_backup_sets SET status='expired' WHERE id IN(SELECT id FROM fx_backup_sets WHERE environment=$1 AND source_type='postgres' AND backup_type='scheduled' AND status='completed' AND pinned_at IS NULL ORDER BY completed_at DESC OFFSET 3) RETURNING object_key`, envName())
	if rows != nil {
		defer rows.Close()
		for rows.Next() {
			var expired string
			if rows.Scan(&expired) == nil {
				_ = os.Remove(filepath.Join(dir, filepath.Base(expired)))
			}
		}
	}
}
func verifyUploaded(ctx context.Context, db *pgxpool.Pool, dir string) {
	var id uuid.UUID
	var key string
	if db.QueryRow(ctx, `SELECT id,object_key FROM fx_backup_sets WHERE status='verifying' AND backup_type='uploaded' ORDER BY created_at FOR UPDATE SKIP LOCKED LIMIT 1`).Scan(&id, &key) != nil {
		return
	}
	path := filepath.Join(dir, filepath.Base(key))
	out, err := exec.CommandContext(ctx, "pg_restore", "--list", path).CombinedOutput()
	if err != nil {
		_, _ = db.Exec(ctx, `UPDATE fx_backup_sets SET status='failed',completed_at=now()WHERE id=$1`, id)
		slog.Error("uploaded backup invalid", "id", id, "error", err, "output", string(out))
		return
	}
	_, _ = db.Exec(ctx, `UPDATE fx_backup_sets SET status='completed',verified_at=now(),completed_at=now()WHERE id=$1`, id)
}
func runRestore(ctx context.Context, db *pgxpool.Pool, dsn, dir string) {
	var id, backupID uuid.UUID
	var key string
	var protection *uuid.UUID
	err := db.QueryRow(ctx, `SELECT r.id,r.backup_set_id,b.object_key,r.protective_backup_id FROM fx_restore_jobs r JOIN fx_backup_sets b ON b.id=r.backup_set_id AND b.status='completed' WHERE r.status IN('approved','preparing','restoring') ORDER BY r.requested_at LIMIT 1`).Scan(&id, &backupID, &key, &protection)
	if err != nil {
		return
	}
	if protection == nil {
		pid := uuid.New()
		_, err = db.Exec(ctx, `INSERT INTO fx_backup_sets(id,environment,source_type,backup_type,engine_version,object_key,status,pinned_at,retention_hold_reason)VALUES($1,$2,'postgres','full','postgres-18',$3,'queued',now(),'protective backup before restore')`, pid, envName(), pid.String()+".dump")
		if err == nil {
			_, _ = db.Exec(ctx, `UPDATE fx_restore_jobs SET protective_backup_id=$2,status='preparing'WHERE id=$1`, id, pid)
		}
		return
	}
	var protectionStatus string
	if db.QueryRow(ctx, `SELECT status FROM fx_backup_sets WHERE id=$1`, *protection).Scan(&protectionStatus) != nil {
		return
	}
	if protectionStatus == "failed" {
		_, _ = db.Exec(ctx, `UPDATE fx_restore_jobs SET status='failed',validation_summary='{"error":"protective backup failed"}',completed_at=now()WHERE id=$1`, id)
		return
	}
	if protectionStatus != "completed" {
		return
	}
	_, _ = db.Exec(ctx, `UPDATE fx_restore_jobs SET status='restoring'WHERE id=$1`, id)
	tempName := "flowx_verify_" + strings.ReplaceAll(id.String(), "-", "")[:12]
	tempDSN, err := databaseDSN(dsn, tempName)
	if err != nil {
		failRestore(ctx, db, id, err)
		return
	}
	_, _ = exec.CommandContext(ctx, "dropdb", "--if-exists", "--maintenance-db", dsn, tempName).CombinedOutput()
	if out, e := exec.CommandContext(ctx, "createdb", "--maintenance-db", dsn, tempName).CombinedOutput(); e != nil {
		failRestore(ctx, db, id, fmt.Errorf("createdb: %w: %s", e, out))
		return
	}
	defer exec.CommandContext(context.Background(), "dropdb", "--if-exists", "--maintenance-db", dsn, tempName).Run()
	path := filepath.Join(dir, filepath.Base(key))
	if out, e := exec.CommandContext(ctx, "pg_restore", "--exit-on-error", "--no-owner", "--no-privileges", "--dbname", tempDSN, path).CombinedOutput(); e != nil {
		failRestore(ctx, db, id, fmt.Errorf("pg_restore: %w: %s", e, out))
		return
	}
	verify, err := pgxpool.New(ctx, tempDSN)
	if err != nil {
		failRestore(ctx, db, id, err)
		return
	}
	defer verify.Close()
	var users, links int64
	err = verify.QueryRow(ctx, `SELECT(SELECT count(*)FROM fx_users),(SELECT count(*)FROM fx_tracking_links)`).Scan(&users, &links)
	if err != nil {
		failRestore(ctx, db, id, err)
		return
	}
	if _, err = db.Exec(ctx, `UPDATE fx_restore_jobs SET status='ready_to_switch',validation_summary=jsonb_build_object('isolated_restore',true,'users',$2::bigint,'links',$3::bigint),completed_at=now()WHERE id=$1`, id, users, links); err != nil {
		slog.Error("restore status update failed", "id", id, "error", err)
	}
}
func failRestore(ctx context.Context, db *pgxpool.Pool, id uuid.UUID, err error) {
	slog.Error("restore validation failed", "id", id, "error", err)
	if _, updateErr := db.Exec(ctx, `UPDATE fx_restore_jobs SET status='failed',validation_summary=jsonb_build_object('error',$2::text),completed_at=now()WHERE id=$1`, id, err.Error()); updateErr != nil {
		slog.Error("restore failure status update failed", "id", id, "error", updateErr)
	}
}
func databaseDSN(raw, name string) (string, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return "", err
	}
	u.Path = "/" + name
	return u.String(), nil
}
func envName() string {
	if v := os.Getenv("FLOWX_ENV"); v != "" {
		return v
	}
	return "development"
}
