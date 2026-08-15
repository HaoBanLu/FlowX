package main

import (
	"database/sql"
	"fmt"
	"os"

	_ "github.com/ClickHouse/clickhouse-go/v2"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
)

func main() {
	if len(os.Args) != 3 || (os.Args[1] != "postgres" && os.Args[1] != "clickhouse") {
		fmt.Fprintln(os.Stderr, "usage: migrator <postgres|clickhouse> <up|status|version>")
		os.Exit(2)
	}

	dsnKey, driverName, dialect, defaultDir := "FLOWX_POSTGRES_DSN", "pgx", "postgres", "/migrations/postgres"
	if os.Args[1] == "clickhouse" {
		dsnKey, driverName, dialect, defaultDir = "FLOWX_CLICKHOUSE_DSN", "clickhouse", "clickhouse", "/migrations/clickhouse"
	}
	dsn := os.Getenv(dsnKey)
	if dsn == "" {
		fmt.Fprintf(os.Stderr, "%s is required\n", dsnKey)
		os.Exit(2)
	}
	db, err := sql.Open(driverName, dsn)
	if err != nil {
		panic(err)
	}
	defer db.Close()
	if os.Args[1] == "postgres" {
		db.SetMaxOpenConns(1)
		if _, err := db.Exec(`SELECT pg_advisory_lock(hashtext('flowx:schema-migrations'))`); err != nil {
			panic(err)
		}
		defer func() { _, _ = db.Exec(`SELECT pg_advisory_unlock(hashtext('flowx:schema-migrations'))`) }()
	}
	if err := goose.SetDialect(dialect); err != nil {
		panic(err)
	}
	dir := os.Getenv("FLOWX_MIGRATION_DIR")
	if dir == "" {
		dir = defaultDir
	}
	if err := goose.Run(os.Args[2], db, dir); err != nil {
		panic(err)
	}
}
