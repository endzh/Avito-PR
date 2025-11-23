package main

import (
	"avito/internal/config"
	"avito/internal/handlers"
	"avito/internal/logger"
	"avito/internal/seed"
	"avito/internal/service"
	"avito/internal/store"
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-migrate/migrate/v4"
	_ "github.com/golang-migrate/migrate/v4/database/postgres"
	_ "github.com/golang-migrate/migrate/v4/source/file"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Printf("Failed to load config: %v", err)
		os.Exit(1)
	}

	log := logger.New(cfg.Logging.Level)

	log.Info(context.Background(), "starting PR reviewer service",
		"version", "1.0.0", "log_level", cfg.Logging.Level)

	if err := runMigrations(cfg.Database.URL, log); err != nil {
		log.Error(context.Background(), "failed to run migrations", "error", err)
		os.Exit(1)
	}

	dbStore, err := store.NewPostgresStore(cfg.Database.URL, log)
	if err != nil {
		log.Error(context.Background(), "failed to connect to database", "error", err)
		os.Exit(1)
	}

	txManager := store.NewTransactionManager(dbStore.DB(), log)
	lockManager := store.NewAdvisoryLock(dbStore.DB(), log)
	queryBuilder := store.NewQueryBuilder()
	authService := store.NewAuthorizationService()

	reviewerService := service.NewReviewerService(
		dbStore, dbStore, dbStore, txManager, lockManager, authService, queryBuilder, log,
	)

	if os.Getenv("SEED_DATA") == "true" {
		seedCtx := context.Background()
		log.Info(seedCtx, "seeding test data")
		if err := seedData(seedCtx, reviewerService, log); err != nil {
			log.Warn(seedCtx, "failed to seed test data", "error", err)
		}
	}

	teamHandler := handlers.NewTeamHandler(reviewerService, log)
	userHandler := handlers.NewUserHandler(reviewerService, log)
	prHandler := handlers.NewPRHandler(reviewerService, log)
	healthHandler := handlers.NewHealthHandler()

	r := setupRouter(teamHandler, userHandler, prHandler, healthHandler, log)

	srv := &http.Server{
		Addr:         ":" + cfg.Server.Port,
		Handler:      r,
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 15 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(),
		syscall.SIGINT, syscall.SIGTERM, syscall.SIGQUIT)
	defer stop()

	serverErr := make(chan error, 1)
	go func() {
		log.Info(ctx, "server starting", "port", cfg.Server.Port)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			serverErr <- err
		}
	}()

	select {
	case err := <-serverErr:
		log.Error(ctx, "server failed to start", "error", err)
		os.Exit(1)
	case <-ctx.Done():
		log.Info(ctx, "shutdown signal received")

		shutdownCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()

		if err := srv.Shutdown(shutdownCtx); err != nil {
			log.Error(ctx, "server forced to shutdown", "error", err)
			os.Exit(1)
		}

		log.Info(ctx, "server exited gracefully")
	}
}

func seedData(ctx context.Context, reviewerService *service.ReviewerService, log logger.Logger) error {
	return seed.SeedData(ctx, reviewerService)
}

func runMigrations(connStr string, log logger.Logger) error {
	log.Info(context.Background(), "running database migrations")

	m, err := migrate.New("file://migrations", connStr)
	if err != nil {
		return fmt.Errorf("create migrate instance: %w", err)
	}

	if err := m.Up(); err != nil && err != migrate.ErrNoChange {
		return fmt.Errorf("run migrations: %w", err)
	}

	log.Info(context.Background(), "database migrations completed successfully")
	return nil
}

func setupRouter(
	teamHandler *handlers.TeamHandler,
	userHandler *handlers.UserHandler,
	prHandler *handlers.PRHandler,
	healthHandler *handlers.HealthHandler,
	log logger.Logger,
) *gin.Engine {
	r := gin.New()

	r.Use(handlers.LoggingMiddleware(log))
	r.Use(handlers.ResponseFormatMiddleware())
	r.Use(gin.Recovery())

	r.POST("/team/add", teamHandler.CreateTeam)
	r.GET("/team/get", teamHandler.GetTeam)

	r.POST("/users/setIsActive", userHandler.UpdateUserActivity)
	r.GET("/users/getReview", userHandler.GetUserReviewPRs)

	r.POST("/pullRequest/create", prHandler.CreatePR)
	r.POST("/pullRequest/merge", prHandler.MergePR)
	r.POST("/pullRequest/reassign", prHandler.ReassignReviewer)

	r.GET("/health", healthHandler.HealthCheck)

	return r
}
