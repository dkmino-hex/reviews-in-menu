package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"review-breaker/backend/internal/adapters/credentials"
	"review-breaker/backend/internal/adapters/files"
	"review-breaker/backend/internal/adapters/postgres"
	"review-breaker/backend/internal/application"
	"review-breaker/backend/internal/httpapi"
	"review-breaker/backend/migrations"

	"github.com/jackc/pgx/v5/pgxpool"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	db, err := pgxpool.New(ctx, "")
	if err != nil {
		return err
	}
	defer db.Close()
	store := postgres.New(db)
	users := application.Accounts{AccountsStore: store, Passwords: credentials.Passwords{}}
	reviews := application.Reviews{ReviewReader: store, ReviewWriter: store}

	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "migrate":
			return migrations.Run(ctx, db)
		case "create-admin":
			return users.Create(ctx, os.Getenv("ADMIN_LOGIN"), os.Getenv("ADMIN_NAME"), os.Getenv("ADMIN_PASSWORD"), "admin")
		default:
			return errors.New("use migrate or create-admin")
		}
	}

	if err := migrations.Run(ctx, db); err != nil {
		return err
	}

	addr := os.Getenv("HTTP_ADDR")
	if addr == "" {
		addr = "127.0.0.1:8081"
	}
	photos := os.Getenv("PHOTO_DIR")
	if photos == "" {
		photos = "photos"
	}
	if err := os.MkdirAll(photos, 0700); err != nil {
		return err
	}
	server := &http.Server{
		Addr:              addr,
		Handler:           httpapi.New(application.Catalog{Store: store, Files: files.Directory(photos)}, application.Quality{Store: store}, users, reviews, store, db.Ping, os.Getenv("COOKIE_SECURE") != "false"),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       20 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       time.Minute,
		MaxHeaderBytes:    32 << 10,
	}
	serverErrors := make(chan error, 1)
	go cleanReviewArchive(ctx, reviews)
	go func() {
		log.Printf("API listening on %s", addr)
		serverErrors <- server.ListenAndServe()
	}()
	select {
	case err := <-serverErrors:
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}
		return nil
	case <-ctx.Done():
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		return server.Shutdown(shutdown)
	}
}

func cleanReviewArchive(ctx context.Context, reviews application.Reviews) {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		query, cancel := context.WithTimeout(ctx, 10*time.Second)
		err := reviews.CleanReviewArchive(query)
		cancel()
		if err != nil && ctx.Err() == nil {
			log.Printf("review archive cleanup: %v", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
