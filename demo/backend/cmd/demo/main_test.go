package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go.uber.org/zap"
)

type fixedLogClock struct{}

func (fixedLogClock) Now() time.Time                         { return time.Unix(1700000000, 0) }
func (fixedLogClock) NewTicker(d time.Duration) *time.Ticker { return time.NewTicker(d) }

func TestProductionLogsRetainEveryRecord(t *testing.T) {
	cfg := productionLogConfig()
	if len(cfg.OutputPaths) != 1 || cfg.OutputPaths[0] != "stdout" {
		t.Fatalf("application logs must use stdout: %v", cfg.OutputPaths)
	}
	path := filepath.Join(t.TempDir(), "server.jsonl")
	cfg.OutputPaths = []string{path}
	logger, err := cfg.Build(zap.WithClock(fixedLogClock{}))
	if err != nil {
		t.Fatal(err)
	}
	// A fixed time keeps identical messages in one sampling window.
	const requests = 250
	for i := range requests {
		logger.Info("HTTP request", zap.Int("status", 200), zap.Int64("durationMs", int64(i)))
	}
	logger.Error("server stopped", zap.Error(errors.New("test failure")))
	if err := logger.Sync(); err != nil {
		t.Fatal(err)
	}
	file, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	scanner := bufio.NewScanner(file)
	count := 0
	for scanner.Scan() {
		var row map[string]any
		if err := json.Unmarshal(scanner.Bytes(), &row); err != nil {
			t.Fatal(err)
		}
		if row["ts"] != float64(1700000000) || row["caller"] == nil || row["time"] != nil {
			t.Fatalf("invalid production metadata: %s", scanner.Text())
		}
		if count < requests {
			if row["level"] != "info" || row["msg"] != "HTTP request" || row["status"] != float64(200) || row["durationMs"] != float64(count) {
				t.Fatalf("missing or malformed request %d: %s", count, scanner.Text())
			}
		} else if row["level"] != "error" || row["msg"] != "server stopped" || row["error"] != "test failure" || !strings.Contains(rowString(row, "stacktrace"), "TestProductionLogsRetainEveryRecord") {
			t.Fatalf("invalid error record: %s", scanner.Text())
		}
		count++
	}
	if err := scanner.Err(); err != nil {
		t.Fatal(err)
	}
	if count != requests+1 {
		t.Fatalf("got %d records, want %d; audit logs must not be sampled", count, requests+1)
	}
}

func rowString(row map[string]any, key string) string {
	value, _ := row[key].(string)
	return value
}
