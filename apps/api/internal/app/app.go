package app

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"net/http"
	"time"

	"flightscan/apps/api/internal/auth"
	"flightscan/apps/api/internal/config"
	"flightscan/apps/api/internal/db"
	"flightscan/apps/api/internal/httpapi"
	"flightscan/apps/api/internal/model"
	"flightscan/apps/api/internal/notify"
	"flightscan/apps/api/internal/search"

	_ "modernc.org/sqlite"
)

type App struct {
	Config    config.Config
	DB        *sql.DB
	Server    *http.Server
	Scheduler *search.Scheduler
}

func New(cfg config.Config) (*App, error) {
	database, err := sql.Open("sqlite", cfg.DatabasePath)
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}

	database.SetConnMaxLifetime(5 * time.Minute)
	database.SetMaxOpenConns(1)

	if err := db.Migrate(context.Background(), database); err != nil {
		return nil, fmt.Errorf("migrate database: %w", err)
	}

	repository := db.NewRepository(database)

	if err := bootstrapAdmin(context.Background(), repository, cfg); err != nil {
		return nil, fmt.Errorf("bootstrap admin: %w", err)
	}

	provider, err := search.NewProvider(cfg)
	if err != nil {
		return nil, fmt.Errorf("flight provider: %w", err)
	}
	log.Printf("flight provider: %s", provider.Name())

	var senders []notify.Sender
	if cfg.ResendAPIKey != "" {
		senders = append(senders, notify.NewResendSender(cfg.ResendAPIKey, cfg.ResendFromAddress))
		log.Printf("email: Resend active (from=%s)", cfg.ResendFromAddress)
	} else {
		senders = append(senders, notify.NewNoOpEmailSender())
		log.Printf("email: RESEND_API_KEY not set — email notifications disabled")
	}
	senders = append(senders, notify.NewSMSSender(cfg.ClickSendSender))
	notifier := notify.NewMultiplexer(senders...)
	service := search.NewService(repository, notifier, provider)
	router := httpapi.NewRouter(repository, service, notifier, cfg)

	server := &http.Server{
		Addr:              cfg.HTTPAddress,
		Handler:           router,
		ReadHeaderTimeout: 5 * time.Second,
	}

	return &App{
		Config:    cfg,
		DB:        database,
		Server:    server,
		Scheduler: search.NewScheduler(service, cfg.DailySearchHour),
	}, nil
}

func (a *App) Run(ctx context.Context) error {
	defer a.DB.Close()

	go a.Scheduler.Start(ctx)

	errCh := make(chan error, 1)
	go func() {
		if err := a.Server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()

	select {
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		return a.Server.Shutdown(shutdownCtx)
	case err := <-errCh:
		return err
	}
}

// bootstrapAdmin creates a default admin user if none exists.
// It returns an error if FLIGHTSCAN_ADMIN_PWD is not set and no admin exists yet.
func bootstrapAdmin(ctx context.Context, repo *db.Repository, cfg config.Config) error {
	count, err := repo.CountAdmins(ctx)
	if err != nil {
		return fmt.Errorf("count admins: %w", err)
	}
	if count > 0 {
		return nil
	}
	if cfg.AdminPassword == "" {
		return errors.New("no admin user exists and FLIGHTSCAN_ADMIN_PWD is not set — cannot start")
	}

	hash, err := auth.HashPassword(cfg.AdminPassword)
	if err != nil {
		return fmt.Errorf("hash admin password: %w", err)
	}

	_, err = repo.CreateUser(ctx, model.User{
		Username:     "admin",
		Name:         "Administrator",
		Timezone:     "America/Chicago",
		IsAdmin:      true,
		PasswordHash: hash,
	})
	if err != nil {
		return fmt.Errorf("create admin user: %w", err)
	}
	log.Printf("Created default admin user 'admin' from FLIGHTSCAN_ADMIN_PWD")
	return nil
}
