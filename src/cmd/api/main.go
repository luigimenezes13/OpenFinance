// Command api serves the OpenFinance HTTP API.
package main

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/luigimenezes13/OpenFinance/src/internal/api"
	"github.com/luigimenezes13/OpenFinance/src/internal/ledger"
	"github.com/luigimenezes13/OpenFinance/src/internal/mockbank"
	"github.com/luigimenezes13/OpenFinance/src/internal/postgres"
	"github.com/luigimenezes13/OpenFinance/src/internal/user"
)

const shutdownTimeout = 10 * time.Second

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if err := run(log); err != nil {
		log.Error("api stopped", "error", err)
		os.Exit(1)
	}
}

func run(log *slog.Logger) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	c, err := loadConfig(os.Getenv)
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}
	db, err := postgres.Open(ctx, c.databaseURL)
	if err != nil {
		return err
	}
	defer db.Close()

	verify, err := user.NewVerifier(c.googleClientID, log)
	if err != nil {
		return err
	}
	provider, err := newProvider(c)
	if err != nil {
		return err
	}
	s := api.NewServer(ledger.NewStore(db), user.NewStore(db, verify), provider, db.PingContext, log)
	return serve(ctx, log, &http.Server{Addr: c.addr, Handler: s.Handler(c.origins)})
}

func newProvider(c config) (ledger.Provider, error) {
	if c.provider == "mock" {
		return mockbank.Bank{}, nil
	}
	return nil, fmt.Errorf("provider %s is not ready yet", c.provider)
}

// serve runs srv until ctx is done, then waits for the requests in flight.
func serve(ctx context.Context, log *slog.Logger, srv *http.Server) error {
	failed := make(chan error, 1)
	go func() { failed <- srv.ListenAndServe() }()
	log.Info("listening", "addr", srv.Addr)

	select {
	case err := <-failed:
		return fmt.Errorf("listen: %w", err)
	case <-ctx.Done():
	}

	log.Info("shutting down")
	// ctx is already canceled, and Shutdown needs time to drain.
	drain, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	if err := srv.Shutdown(drain); err != nil {
		return fmt.Errorf("shutdown: %w", err)
	}
	return nil
}
