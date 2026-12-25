// Command api serves the ARTA HTTP API.
package main

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/joho/godotenv"

	"arta-api/internal/ai"
	"arta-api/internal/auth"
	"arta-api/internal/chat"
	"arta-api/internal/config"
	"arta-api/internal/httpx"
	"arta-api/internal/insight"
	"arta-api/internal/leader"
	"arta-api/internal/ledger"
	"arta-api/internal/mail"
	"arta-api/internal/market"
	"arta-api/internal/rag"
)

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if err := run(log); err != nil {
		log.Error("api stopped", "error", err)
		os.Exit(1)
	}
}

func run(log *slog.Logger) error {
	_ = godotenv.Load() // .env is for local runs; production sets real variables.

	cfg, err := config.Load(os.Getenv)
	if err != nil {
		return err
	}

	// Opening does not connect: the API starts even while the database is down,
	// /health/ready reports it, and the pool reconnects by itself.
	db, err := sql.Open("pgx", cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer func() { _ = db.Close() }()
	db.SetMaxOpenConns(cfg.MaxOpenConns)
	db.SetMaxIdleConns(cfg.MaxOpenConns)
	db.SetConnMaxIdleTime(5 * time.Minute)

	gin.SetMode(gin.ReleaseMode)
	router, err := httpx.NewRouter(log, cfg.WebOrigins, cfg.TrustedProxies, db.PingContext)
	if err != nil {
		return err
	}
	accounts, err := newAuth(cfg, db, log)
	if err != nil {
		return err
	}
	api := router.Group("/api/v1")
	accounts.Register(api)
	prices := market.NewSource()
	books := ledger.NewService(db, log, prices.Latest)
	books.Register(api, accounts.Authenticate)
	prices.Register(api, accounts.Authenticate, log)
	if cfg.AI.Key == "" {
		log.Warn("AI_API_KEY is empty: Tanya ARTA answers nothing")
	}
	model := ai.NewService(cfg.AI, db, log)
	search := rag.NewService(db, log, model, books)
	chat.NewService(db, log, model, books, search).Register(api, accounts.Authenticate)
	insights := insight.NewService(db, log, model, books)
	insights.Register(api, accounts.Authenticate)

	server := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           router,
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       2 * time.Minute,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// With several copies of the API, one of them does this.
	led := make(chan struct{})
	go func() {
		defer close(led)
		leader.Run(ctx, cfg.DatabaseURL, log, func(ctx context.Context) {
			var wait sync.WaitGroup
			wait.Go(func() {
				repeat(ctx, time.Hour, func(ctx context.Context) {
					if err := accounts.Cleanup(ctx); err != nil && ctx.Err() == nil {
						log.Error("cleanup failed", "error", err)
					}
				})
			})
			// Without a key there is nothing to make vectors or insights with.
			if cfg.AI.Key != "" {
				wait.Go(func() { repeat(ctx, 5*time.Second, search.Work) })
				wait.Go(func() { repeat(ctx, time.Hour, insights.Work) })
				if cfg.AdminEmail != "" {
					wait.Go(func() { repeat(ctx, time.Hour, watch(cfg, model, log)) })
				}
			}
			wait.Wait()
		})
	}()
	// They change once a day, at no fixed hour.
	go repeat(ctx, time.Hour, func(ctx context.Context) {
		if err := prices.Refresh(ctx); err != nil && ctx.Err() == nil {
			log.Warn("no new prices", "error", err)
		}
	})

	failed := make(chan error, 1)
	go func() { failed <- server.ListenAndServe() }()
	log.Info("api listening", "port", cfg.Port, "env", cfg.Env)

	select {
	case err := <-failed:
		return err
	case <-ctx.Done():
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := server.Shutdown(shutdownCtx); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	// Let mail that is already on its way finish, but never hang on it.
	sent := make(chan struct{})
	go func() { accounts.Wait(); close(sent) }()
	select {
	case <-led:
	case <-shutdownCtx.Done():
	}
	select {
	case <-sent:
	case <-shutdownCtx.Done():
		log.Warn("stopped with unsent mail")
	}
	return nil
}

func newAuth(cfg config.Config, db *sql.DB, log *slog.Logger) (*auth.Service, error) {
	admin := ""
	if cfg.AdminEmail == "" {
		log.Warn("ADMIN_EMAIL is empty: no account becomes active by itself")
	} else {
		var ok bool
		if admin, ok = auth.NormalizeEmail(cfg.AdminEmail); !ok {
			return nil, errors.New("ADMIN_EMAIL is not an email address")
		}
	}
	secret := []byte(cfg.JWTAccessSecret)
	if len(secret) == 0 {
		log.Warn("JWT_ACCESS_SECRET is empty: using a random one until the next start")
		secret = []byte(rand.Text() + rand.Text())
	}
	return auth.NewService(auth.Config{
		AccessSecret:        secret,
		AccessTTL:           cfg.JWTAccessTTL,
		RefreshTTL:          cfg.JWTRefreshTTL,
		AdminEmail:          admin,
		WebBaseURL:          cfg.WebBaseURL,
		VerificationsPerDay: cfg.RegistrationEmailsPerDay,
	}, db, smtp(cfg), log), nil
}

// watch mails the admin when the AI runs out of money.
func watch(cfg config.Config, model *ai.Service, log *slog.Logger) func(context.Context) {
	post := smtp(cfg)
	return func(ctx context.Context) {
		err := model.Watch(ctx, func(ctx context.Context, subject, text string) error {
			ctx, cancel := context.WithTimeout(ctx, time.Minute)
			defer cancel()
			return post.Send(ctx, mail.Message{To: cfg.AdminEmail, Subject: subject, Text: "Halo,\n\n" + text + "\nARTA\n"})
		})
		if err != nil && ctx.Err() == nil {
			log.Warn("could not watch the AI budget", "error", httpx.SafeError(err))
		}
	}
}

func smtp(cfg config.Config) mail.SMTP {
	return mail.SMTP{
		Host: cfg.SMTPHost, Port: cfg.SMTPPort,
		Username: cfg.SMTPUsername, Password: cfg.SMTPPassword, From: cfg.SMTPFrom,
	}
}

// repeat runs work now and then after every interval until ctx ends.
func repeat(ctx context.Context, interval time.Duration, work func(context.Context)) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		work(ctx)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
