//go:build integration

package provider

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"watchAlert/internal/models"
)

// 该 DSN 指向 InSQL 生产库，测试仅执行 SELECT，禁止任何写操作。
// 默认 go test ./... 不会编译本文件，只有显式加 -tags integration 才会运行。
const inSQLIntegrationDSN = "sqlserver://sa:sgsg7703597sa@10.44.19.10:1433?database=Runtime&connection+timeout=15&encrypt=disable&TrustServerCertificate=true"

func TestInSQLIntegration(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	// 1. 驱动必须已注册，且能真实连上生产库。
	db, err := sql.Open("sqlserver", inSQLIntegrationDSN)
	if err != nil {
		t.Fatalf("sql.Open(sqlserver) failed: %v", err)
	}
	defer db.Close()
	db.SetMaxOpenConns(4)

	if err := db.PingContext(ctx); err != nil {
		t.Fatalf("Ping failed: %v", err)
	}
	t.Log("Ping OK: sqlserver driver registered and connected")

	// 2. 只读查询：SELECT TOP 3，确认表可读。
	rows, err := db.QueryContext(ctx, "SELECT TOP 3 TagName FROM Runtime.dbo._Tag")
	if err != nil {
		t.Fatalf("SELECT TOP 3 TagName FROM Runtime.dbo._Tag failed: %v", err)
	}
	var names []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			rows.Close()
			t.Fatalf("scan TagName failed: %v", err)
		}
		names = append(names, name)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		t.Fatalf("iterate TagName rows failed: %v", err)
	}
	rows.Close()
	t.Logf("SELECT TOP 3 OK: rows=%d, sample=%v", len(names), names)
	if len(names) == 0 {
		t.Error("SELECT TOP 3 returned no rows")
	}

	// 3. 通过 Provider 执行参数化只读查询；无测点值时至少证明 SQL 执行无错。
	client, err := NewInSQLClient(models.AlertDataSource{
		HTTP: models.HTTP{URL: inSQLIntegrationDSN, Timeout: 30},
	})
	if err != nil {
		t.Fatalf("NewInSQLClient failed: %v", err)
	}
	if closer, ok := client.(*InSQLProvider); ok {
		defer closer.db.Close()
	}

	metrics, err := client.Query("SysCritErrCnt")
	if err != nil {
		t.Fatalf("Query(SysCritErrCnt) failed: %v", err)
	}
	t.Logf("Query(SysCritErrCnt) OK: metrics=%d", len(metrics))
	if len(metrics) > 0 {
		t.Logf("Query(SysCritErrCnt) sample: name=%s value=%v ts=%d", metrics[0].Name, metrics[0].Value, metrics[0].Timestamp)
	}

	// 4. 前端实际使用的专用配置路径（Addr=host:port + 独立账号），验证拆分拼装正确。
	client2, err := NewInSQLClient(models.AlertDataSource{
		Type: InSQLDsProvider,
		InSQLConfig: models.DsInSQLConfig{
			Addr:     "10.44.19.10:1433",
			Database: "Runtime",
			User:     "sa",
			Password: "sgsg7703597sa",
			TagName:  "SysCritErrCnt",
			Timeout:  30,
		},
	})
	if err != nil {
		t.Fatalf("NewInSQLClient(专用配置) failed: %v", err)
	}
	if p, ok := client2.(*InSQLProvider); ok {
		defer p.db.Close()
	}
	healthy, err := client2.Check()
	if err != nil || !healthy {
		t.Fatalf("Check(专用配置) failed: healthy=%v err=%v", healthy, err)
	}
	t.Log("Check(专用配置 host:port) OK")
	metrics2, err := client2.Query("SysCritErrCnt")
	if err != nil {
		t.Fatalf("Query(专用配置) failed: %v", err)
	}
	t.Logf("Query(专用配置) OK: metrics=%d", len(metrics2))
}
