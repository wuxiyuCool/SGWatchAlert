package provider

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"sync"
	"time"

	_ "github.com/microsoft/go-mssqldb"
	"watchAlert/internal/models"
)

const InSQLDsProvider = "InSQL"

const inSQLQuerySQL = `SELECT TOP 100 DateTime,TagName,Value,Quality FROM Runtime.dbo.AnalogHistory WHERE TagName=@p1 ORDER BY DateTime DESC`

type InSQLProvider struct {
	db             *sql.DB
	windows        sync.Map
	timeout        int
	defaultTagName string
	externalLabels map[string]interface{}
}

func NewInSQLClient(ds models.AlertDataSource) (MetricsFactoryProvider, error) {
	cfg := ds.InSQLConfig
	connStr := cfg.Addr
	timeout := cfg.Timeout
	if connStr == "" {
		// 兼容旧配置：HTTP.URL 存 DSN，Auth.User/Pass 存账号密码。
		connStr = ds.HTTP.URL
		if ds.Auth.User != "" {
			connStr += ";user id=" + ds.Auth.User + ";password=" + ds.Auth.Pass
		}
		timeout = int(ds.HTTP.Timeout)
	} else if !strings.HasPrefix(connStr, "sqlserver://") {
		// 专用配置：Addr 为 host:port，拆开拼装 ADO 连接串（go-mssqldb 不接受 server=host:port 写法）。
		host, port := connStr, "1433"
		if i := strings.LastIndex(connStr, ":"); i > 0 {
			host, port = connStr[:i], connStr[i+1:]
		}
		parts := []string{"server=" + host, "port=" + port}
		if cfg.User != "" {
			parts = append(parts, "user id="+cfg.User, "password="+cfg.Password)
		}
		if cfg.Database != "" {
			parts = append(parts, "database="+cfg.Database)
		}
		parts = append(parts, "encrypt=disable", "TrustServerCertificate=true")
		connStr = strings.Join(parts, ";")
	}
	if timeout <= 0 {
		timeout = 30
	}

	db, err := sql.Open("sqlserver", connStr)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(4)

	return &InSQLProvider{
		db:             db,
		timeout:        timeout,
		defaultTagName: cfg.TagName,
		externalLabels: ds.Labels,
	}, nil
}

func (v *InSQLProvider) Query(tagName string) ([]Metrics, error) {
	if tagName == "" {
		tagName = v.defaultTagName
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(v.timeout)*time.Second)
	defer cancel()

	rows, err := v.db.QueryContext(ctx, inSQLQuerySQL, tagName)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var raw []insqlRow
	for rows.Next() {
		var row insqlRow
		if err := rows.Scan(&row.DateTime, &row.TagName, &row.Value, &row.Quality); err != nil {
			return nil, err
		}
		raw = append(raw, row)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	windowValue, _ := v.windows.LoadOrStore(tagName, newRingWindow(100))
	window := windowValue.(*ringWindow)
	for _, m := range parseInSQLRows(raw) {
		window.Push(m)
	}
	return window.Snapshot(), nil
}

func (v *InSQLProvider) QueryRange(tagName string, start, end time.Time, _ time.Duration) ([]Metrics, error) {
	if tagName == "" {
		tagName = v.defaultTagName
	}
	windowValue, ok := v.windows.Load(tagName)
	if !ok {
		return []Metrics{}, nil
	}

	startMs, endMs := start.UnixMilli(), end.UnixMilli()
	var result []Metrics
	for _, m := range windowValue.(*ringWindow).Snapshot() {
		if m.Timestamp >= startMs && m.Timestamp <= endMs {
			result = append(result, m)
		}
	}
	return result, nil
}

func (v *InSQLProvider) Check() (bool, error) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(v.timeout)*time.Second)
	defer cancel()

	var one int
	if err := v.db.QueryRowContext(ctx, "SELECT TOP 1 1 FROM Runtime.dbo._Tag").Scan(&one); err != nil {
		return false, err
	}
	return true, nil
}

func (v *InSQLProvider) GetExternalLabels() map[string]interface{} {
	return v.externalLabels
}

func (v *InSQLProvider) Write(_ context.Context, _ []Metrics, _ map[string]string) error {
	return errors.New("InSQL is read-only, write operation forbidden")
}
