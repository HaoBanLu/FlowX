package analyticsdb

import (
	"testing"

	"github.com/ClickHouse/clickhouse-go/v2"
)

func TestApplyPoolDefaults(t *testing.T) {
	opt, err := clickhouse.ParseDSN("clickhouse://user:secret@clickhouse:9000/flowx")
	if err != nil {
		t.Fatal(err)
	}
	applyPoolDefaults(opt)
	if opt.MaxOpenConns != defaultMaxOpenConns || opt.MaxIdleConns != defaultMaxIdleConns {
		t.Fatalf("pool = %d/%d", opt.MaxOpenConns, opt.MaxIdleConns)
	}
}

func TestApplyPoolDefaultsKeepsDSNValues(t *testing.T) {
	opt, err := clickhouse.ParseDSN("clickhouse://user:secret@clickhouse:9000/flowx?max_open_conns=4")
	if err != nil {
		t.Fatal(err)
	}
	applyPoolDefaults(opt)
	if opt.MaxOpenConns != 4 || opt.MaxIdleConns != 4 {
		t.Fatalf("pool = %d/%d", opt.MaxOpenConns, opt.MaxIdleConns)
	}
}
