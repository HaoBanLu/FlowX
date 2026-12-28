package analyticsdb

import (
	"context"
	"fmt"
	"time"

	"github.com/ClickHouse/clickhouse-go/v2"
)

const (
	defaultMaxOpenConns = 20
	defaultMaxIdleConns = 10
)

// Open connects to ClickHouse. Pool sizes in the DSN (max_open_conns, max_idle_conns) take precedence.
func Open(ctx context.Context, dsn string) (clickhouse.Conn, error) {
	opt, err := clickhouse.ParseDSN(dsn)
	if err != nil {
		return nil, fmt.Errorf("parse clickhouse dsn: %w", err)
	}
	applyPoolDefaults(opt)
	conn, err := clickhouse.Open(opt)
	if err != nil {
		return nil, fmt.Errorf("open clickhouse: %w", err)
	}
	checkCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := conn.Ping(checkCtx); err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("ping clickhouse: %w", err)
	}
	return conn, nil
}

func applyPoolDefaults(opt *clickhouse.Options) {
	if opt.MaxIdleConns <= 0 {
		opt.MaxIdleConns = defaultMaxIdleConns
	}
	if opt.MaxOpenConns <= 0 {
		opt.MaxOpenConns = defaultMaxOpenConns
	}
	if opt.MaxOpenConns < opt.MaxIdleConns {
		opt.MaxIdleConns = opt.MaxOpenConns
	}
}
