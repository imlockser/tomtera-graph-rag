package main

import (
	"backend/internal/config"
	"backend/internal/database"
	"backend/internal/handlers"
	"backend/internal/repositories"
	"backend/internal/router"
	"backend/internal/services"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/dbos-inc/dbos-transact-golang/dbos"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(
		os.Stdout,
		&slog.HandlerOptions{
			Level: slog.LevelDebug,
		},
	))

	slog.SetDefault(logger)

	if err := run(); err != nil {
		slog.Error("Application failed", "error", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}

	pool, err := database.Connect(context.Background(), cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()

	slog.Info("Database connected")

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	s3Config, err := awsconfig.LoadDefaultConfig(ctx,
		awsconfig.WithRegion(cfg.S3Region),
		awsconfig.WithCredentialsProvider(credentials.NewStaticCredentialsProvider(cfg.S3AccessKeyID, cfg.S3SecretAccessKey, "")),
	)
	if err != nil {
		return fmt.Errorf("load S3 SDK configuration: %T", err)
	}
	s3Client := s3.NewFromConfig(s3Config, func(options *s3.Options) {
		options.BaseEndpoint = &cfg.S3EndpointURL
		options.UsePathStyle = true
	})

	systemPool, err := database.Connect(ctx, cfg.DBOSDatabaseURL)
	if err != nil {
		return fmt.Errorf("connect DBOS database: %w", err)
	}
	defer systemPool.Close()

	dbosClient, err := dbos.NewClient(context.Background(), dbos.ClientConfig{
		AppName:     cfg.DBOSAppName,
		DatabaseURL: cfg.DBOSDatabaseURL,
		Logger:      slog.Default(),
	})
	if err != nil {
		return fmt.Errorf("create DBOS client: %w", err)
	}
	defer func() {
		if err := dbos.Shutdown(dbosClient, 5*time.Second); err != nil {
			slog.Error("Failed to shut down DBOS client")
		}
	}()

	client, ok := dbosClient.(dbos.Context)
	if !ok {
		return errors.New("DBOS client does not provide a context")
	}
	artifacts := services.NewArtifactStore(s3Client, cfg.S3Bucket)
	service := services.NewConversationService(
		repositories.NewConversationRepository(pool), client, systemPool, cfg.DBOSAppName, cfg.DBOSQueue,
		artifacts, cfg.HistoryTurnLimit,
	)
	r := router.New(handlers.NewConversationHandler(service), handlers.NewSSEHandler(service), handlers.NewDocumentHandler(artifacts), cfg.CORSOrigin)
	server := &http.Server{
		Addr:              net.JoinHostPort(cfg.Host, fmt.Sprint(cfg.Port)),
		Handler:           r,
		ReadHeaderTimeout: cfg.ReadHeaderTimeout,
		ReadTimeout:       cfg.ReadTimeout,
		WriteTimeout:      cfg.WriteTimeout,
		IdleTimeout:       cfg.IdleTimeout,
		BaseContext:       func(net.Listener) context.Context { return ctx },
	}

	workerCtx, stopWorker := context.WithCancel(ctx)
	workerDone := make(chan struct{})
	go func() {
		defer close(workerDone)
		service.FinalizeRuns(workerCtx)
	}()
	defer func() {
		stopWorker()
		<-workerDone
	}()

	listener, err := net.Listen("tcp", server.Addr)
	if err != nil {
		return fmt.Errorf("server failed: %w", err)
	}

	serverErr := make(chan error, 1)

	go func() {
		slog.Info("Server starting", "address", listener.Addr().String())
		serverErr <- server.Serve(listener)
	}()

	select {
	case err := <-serverErr:
		if !errors.Is(err, http.ErrServerClosed) {
			return fmt.Errorf("server failed: %w", err)
		}
		return nil

	case <-ctx.Done():
		slog.Info("Shutdown signal received")
	}

	stop()

	shutdownCtx, cancel := context.WithTimeout(
		context.Background(),
		cfg.ShutdownTimeout,
	)
	defer cancel()

	if err := server.Shutdown(shutdownCtx); err != nil {
		_ = server.Close()
		return fmt.Errorf("shutdown error: %w", err)
	}

	slog.Info("Server stopped gracefully")

	return nil
}
