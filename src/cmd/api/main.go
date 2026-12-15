// Command api serves the OpenFinance HTTP API.
package main

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/google/uuid"

	"github.com/luigimenezes13/OpenFinance/src/internal/api"
	"github.com/luigimenezes13/OpenFinance/src/internal/ledger"
	"github.com/luigimenezes13/OpenFinance/src/internal/mockbank"
	"github.com/luigimenezes13/OpenFinance/src/internal/pluggy"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/adapter/eventlog"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/adapter/persistence"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/application/connectinstitution"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/application/consolidateportfolio"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/application/listconnections"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/application/synchronizeconnection"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/institution"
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
	selected := providersOf[c.provider](c)
	s := api.NewServer(ledger.NewStore(db), user.NewStore(db, verify), selected.ledger, newPortfolio(selected.investments, db, log), db.PingContext, log)
	return serve(ctx, log, &http.Server{Addr: c.addr, Handler: s.Handler(c.origins)})
}

// providers are what one provider reads: bank accounts and investments.
type providers struct {
	ledger      ledger.Provider
	investments institution.Provider
}

var providersOf = map[string]func(config) providers{
	"mock":   func(config) providers { return providers{mockbank.Bank{}, mockbank.Investments{}} },
	"pluggy": pluggyProviders,
}

// pluggyProviders share one client, so the bank accounts and the investments
// log in once and use the same key.
func pluggyProviders(c config) providers {
	client := pluggy.New(c.pluggyBaseURL, c.pluggyClientID, c.pluggyClientSecret)
	return providers{client, pluggy.NewInvestments(client)}
}

func newPortfolio(provider institution.Provider, db *sql.DB, log *slog.Logger) *api.Portfolio {
	connections := persistence.NewConnections(db)
	holdings := persistence.NewHoldings(db)
	dispatcher := eventlog.New(log)
	return &api.Portfolio{
		Connector: connectinstitution.New(connections, provider, dispatcher, time.Now, uuid.New),
		Lister:    listconnections.New(connections),
		Synchronizer: synchronizeconnection.New(synchronizeconnection.Dependencies{
			Connections: connections,
			Holdings:    holdings,
			Provider:    provider,
			Dispatcher:  dispatcher,
			Now:         time.Now,
			NewID:       uuid.New,
		}),
		Consolidator: consolidateportfolio.New(connections, holdings),
	}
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
