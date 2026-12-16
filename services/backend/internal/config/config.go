// Package config manages application configuration.
package config

import (
	"errors"
	"os"
	"time"

	"github.com/caarlos0/env/v11"
	"github.com/joho/godotenv"
)

type Config struct {
	Host              string        `env:"HOST" envDefault:"0.0.0.0"`
	Port              int           `env:"PORT" envDefault:"8080"`
	ReadHeaderTimeout time.Duration `env:"READ_HEADER_TIMEOUT" envDefault:"5s"`
	ReadTimeout       time.Duration `env:"READ_TIMEOUT" envDefault:"15s"`
	WriteTimeout      time.Duration `env:"WRITE_TIMEOUT" envDefault:"30s"`
	IdleTimeout       time.Duration `env:"IDLE_TIMEOUT" envDefault:"60s"`
	ShutdownTimeout   time.Duration `env:"SHUTDOWN_TIMEOUT" envDefault:"10s"`
	DatabaseURL       string        `env:"DATABASE_URL,required"`
	DBOSDatabaseURL   string        `env:"DBOS_SYSTEM_DATABASE_URL,required"`
	DBOSAppName       string        `env:"DBOS_APP_NAME" envDefault:"local-agent"`
	DBOSQueue         string        `env:"DBOS_QUEUE" envDefault:"agent-queue"`
	HistoryTurnLimit  int64         `env:"HISTORY_TURN_LIMIT" envDefault:"5"`
	CORSOrigin        string        `env:"CORS_ORIGIN" envDefault:"http://localhost:5173"`
	S3EndpointURL     string        `env:"S3_ENDPOINT_URL,required,notEmpty"`
	S3Bucket          string        `env:"S3_BUCKET,required,notEmpty"`
	S3AccessKeyID     string        `env:"AWS_ACCESS_KEY_ID,required,notEmpty"`
	S3SecretAccessKey string        `env:"AWS_SECRET_ACCESS_KEY,required,notEmpty"`
	S3Region          string        `env:"AWS_REGION,notEmpty" envDefault:"us-east-1"`
}

func Load() (Config, error) {
	var cfg Config

	_ = godotenv.Load("../../env/backend.env")

	// Local development already configures the shared artifact bucket for the agent.
	agentEnv, _ := godotenv.Read("../../env/agent.env")
	environment := env.ToMap(os.Environ())
	for _, key := range []string{"S3_ENDPOINT_URL", "S3_BUCKET", "AWS_ACCESS_KEY_ID", "AWS_SECRET_ACCESS_KEY"} {
		if _, present := environment[key]; !present && agentEnv[key] != "" {
			environment[key] = agentEnv[key]
		}
	}
	err := env.ParseWithOptions(&cfg, env.Options{Environment: environment})
	if err == nil && cfg.HistoryTurnLimit < 0 {
		err = errors.New("HISTORY_TURN_LIMIT must be non-negative")
	}

	return cfg, err
}
