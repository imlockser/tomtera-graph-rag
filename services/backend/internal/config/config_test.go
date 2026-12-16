package config

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/caarlos0/env/v11"
)

const (
	testDatabaseURL = "postgres://localhost/backend"
	testS3Endpoint  = "http://127.0.0.1:8333"
	testS3Bucket    = "artifacts"
	testS3AccessKey = "fixture-key"
	testS3SecretKey = "fixture-secret"
)

func TestLoadDefaults(t *testing.T) {
	isolateConfig(t)
	t.Setenv("DATABASE_URL", testDatabaseURL)
	t.Setenv("DBOS_SYSTEM_DATABASE_URL", "postgres://localhost/agent_dbos_sys")

	got, err := Load()
	if err != nil {
		t.Fatalf("Load returned %v", err)
	}
	want := Config{
		Host:              "0.0.0.0",
		Port:              8080,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       time.Minute,
		ShutdownTimeout:   10 * time.Second,
		DatabaseURL:       testDatabaseURL,
		DBOSDatabaseURL:   "postgres://localhost/agent_dbos_sys",
		DBOSAppName:       "local-agent",
		DBOSQueue:         "agent-queue",
		HistoryTurnLimit:  5,
		CORSOrigin:        "http://localhost:5173",
		S3EndpointURL:     testS3Endpoint,
		S3Bucket:          testS3Bucket,
		S3AccessKeyID:     testS3AccessKey,
		S3SecretAccessKey: testS3SecretKey,
		S3Region:          "us-east-1",
	}
	if got != want {
		t.Fatalf("config = %+v, want %+v", got, want)
	}
}

func TestLoadEnvironmentOverrides(t *testing.T) {
	isolateConfig(t)
	t.Setenv("HOST", "127.0.0.1")
	t.Setenv("PORT", "9090")
	t.Setenv("READ_HEADER_TIMEOUT", "2s")
	t.Setenv("READ_TIMEOUT", "3s")
	t.Setenv("WRITE_TIMEOUT", "4s")
	t.Setenv("IDLE_TIMEOUT", "2m")
	t.Setenv("SHUTDOWN_TIMEOUT", "1s")
	t.Setenv("AWS_REGION", "eu-central-1")
	t.Setenv("HISTORY_TURN_LIMIT", "0")
	t.Setenv("DATABASE_URL", testDatabaseURL)
	t.Setenv("DBOS_SYSTEM_DATABASE_URL", "postgres://localhost/agent_dbos_sys")

	got, err := Load()
	if err != nil {
		t.Fatalf("Load returned %v", err)
	}
	want := Config{
		Host:              "127.0.0.1",
		Port:              9090,
		ReadHeaderTimeout: 2 * time.Second,
		ReadTimeout:       3 * time.Second,
		WriteTimeout:      4 * time.Second,
		IdleTimeout:       2 * time.Minute,
		ShutdownTimeout:   time.Second,
		DatabaseURL:       testDatabaseURL,
		DBOSDatabaseURL:   "postgres://localhost/agent_dbos_sys",
		DBOSAppName:       "local-agent",
		DBOSQueue:         "agent-queue",
		HistoryTurnLimit:  0,
		CORSOrigin:        "http://localhost:5173",
		S3EndpointURL:     testS3Endpoint,
		S3Bucket:          testS3Bucket,
		S3AccessKeyID:     testS3AccessKey,
		S3SecretAccessKey: testS3SecretKey,
		S3Region:          "eu-central-1",
	}
	if got != want {
		t.Fatalf("config = %+v, want %+v", got, want)
	}
}

func TestLoadMissingDatabaseURL(t *testing.T) {
	isolateConfig(t)

	_, err := Load()
	var missing env.VarIsNotSetError
	if !errors.As(err, &missing) || missing.Key != "DATABASE_URL" {
		t.Fatalf("error = %v, want missing DATABASE_URL", err)
	}
}

func TestLoadInvalidEnvironment(t *testing.T) {
	tests := []struct {
		key   string
		field string
	}{
		{key: "PORT", field: "Port"},
		{key: "READ_TIMEOUT", field: "ReadTimeout"},
	}

	for _, test := range tests {
		t.Run(test.key, func(t *testing.T) {
			isolateConfig(t)
			t.Setenv("DATABASE_URL", testDatabaseURL)
			t.Setenv("DBOS_SYSTEM_DATABASE_URL", "postgres://localhost/agent_dbos_sys")
			t.Setenv(test.key, "invalid")

			_, err := Load()
			var parsed env.ParseError
			if !errors.As(err, &parsed) || parsed.Name != test.field {
				t.Fatalf("error = %v, want a parse error for %s", err, test.field)
			}
		})
	}
}

func isolateConfig(t *testing.T) {
	t.Helper()

	dir := filepath.Join(t.TempDir(), "src", "backend")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)

	for _, key := range []string{
		"HOST", "PORT", "READ_HEADER_TIMEOUT", "READ_TIMEOUT",
		"WRITE_TIMEOUT", "IDLE_TIMEOUT", "SHUTDOWN_TIMEOUT", "DATABASE_URL",
		"DBOS_SYSTEM_DATABASE_URL", "DBOS_APP_NAME", "DBOS_QUEUE", "HISTORY_TURN_LIMIT", "CORS_ORIGIN", "AWS_REGION",
	} {
		t.Setenv(key, "")
		if err := os.Unsetenv(key); err != nil {
			t.Fatalf("unset %s: %v", key, err)
		}
	}
	t.Setenv("S3_ENDPOINT_URL", testS3Endpoint)
	t.Setenv("S3_BUCKET", testS3Bucket)
	t.Setenv("AWS_ACCESS_KEY_ID", testS3AccessKey)
	t.Setenv("AWS_SECRET_ACCESS_KEY", testS3SecretKey)
}
