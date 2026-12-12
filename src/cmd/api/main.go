// Command api serves the OpenFinance HTTP API.
package main

import (
	"context"
	"database/sql"
	"errors"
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
	"github.com/luigimenezes13/OpenFinance/src/internal/outbox"
	"github.com/luigimenezes13/OpenFinance/src/internal/pluggy"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/adapter/centralbank"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/adapter/persistence"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/application/assessinvestorprofile"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/application/assessperformancefee"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/application/connectinstitution"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/application/consolidateportfolio"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/application/listconnections"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/application/listfeeassessments"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/application/measureallocationdrift"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/application/measureperformance"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/application/readinvestorprofile"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/application/synchronizeconnection"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/benchmark"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/fee"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/institution"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/shared/events"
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
	wiring, err := newOutbox(db, log, outbox.DefaultConfig(log))
	if err != nil {
		return err
	}
	selected := providersOf[c.provider](c, db)
	suggestions, err := newAgents(agentsDependencies{
		db:         db,
		measurer:   measureperformance.New(persistence.NewHistory(db), selected.benchmark, time.Now),
		drift:      newDriftMeasurer(db),
		wiring:     wiring,
		allocation: c.allocationSuggestion,
		reasoning:  c.reasoning,
		log:        log,
		now:        time.Now,
	})
	if err != nil {
		return err
	}
	s := api.NewServer(ledger.NewStore(db), user.NewStore(db, verify), selected.ledger, newPortfolio(selected, c.allocationSuggestion, db, wiring.portfolio), db.PingContext, log).
		WithSuggestions(suggestions)
	if err := wiring.queue.Start(ctx); err != nil {
		return err
	}
	served := serve(ctx, log, &http.Server{Addr: c.addr, Handler: s.Handler(c.origins)})
	return errors.Join(served, wiring.queue.Stop(shutdownTimeout))
}

// providers are what one provider reads: bank accounts and investments, and
// the benchmark that the return is compared to.
type providers struct {
	ledger      ledger.Provider
	investments institution.Provider
	benchmark   benchmark.Benchmark
}

// providersOf gives the mock provider a fixed CDI, so it never reaches the
// internet nor stores a fake rate in the table of the real one.
var providersOf = map[string]func(config, *sql.DB) providers{
	"mock": func(config, *sql.DB) providers {
		return providers{mockbank.Bank{}, mockbank.Investments{}, mockbank.CDI{}}
	},
	"pluggy": pluggyProviders,
}

// pluggyProviders share one client, so the bank accounts and the investments
// log in once and use the same key.
func pluggyProviders(c config, db *sql.DB) providers {
	client := pluggy.New(c.pluggyBaseURL, c.pluggyClientID, c.pluggyClientSecret)
	cdi := persistence.NewBenchmarkRates(db, centralbank.NewCDI(c.benchmarkBaseURL))
	return providers{client, pluggy.NewInvestments(client), cdi}
}

// allocationFeatures serve the investor profile and the allocation drift, or
// answer that they are off. Off is the default: serving them to anyone but
// the operator depends on a legal opinion (Res. CVM 19, investment
// consulting).
var allocationFeatures = map[string]func(allocationDependencies) api.AllocationFeature{
	"off": func(allocationDependencies) api.AllocationFeature { return api.AllocationOff{} },
	"on":  allocationOn,
}

type allocationDependencies struct {
	db          *sql.DB
	connections *persistence.Connections
	holdings    *persistence.Holdings
	unitOfWork  events.UnitOfWork
}

// newDriftMeasurer is the measure the agents read. It is built whatever the
// key: with the key off no agent of the roster asks it.
func newDriftMeasurer(db *sql.DB) *measureallocationdrift.Measurer {
	return measureallocationdrift.New(measureallocationdrift.Dependencies{
		Profiles:    persistence.NewInvestorProfiles(db),
		Connections: persistence.NewConnections(db),
		Holdings:    persistence.NewHoldings(db),
		Now:         time.Now,
	})
}

func allocationOn(dependencies allocationDependencies) api.AllocationFeature {
	profiles := persistence.NewInvestorProfiles(dependencies.db)
	return api.AllocationOn{
		Assessor: assessinvestorprofile.New(profiles, dependencies.unitOfWork, time.Now),
		Reader:   readinvestorprofile.New(profiles),
		Measurer: measureallocationdrift.New(measureallocationdrift.Dependencies{
			Profiles:    profiles,
			Connections: dependencies.connections,
			Holdings:    dependencies.holdings,
			Now:         time.Now,
		}),
	}
}

func newPortfolio(selected providers, allocation string, db *sql.DB, unitOfWork events.UnitOfWork) *api.Portfolio {
	provider := selected.investments
	connections := persistence.NewConnections(db)
	holdings := persistence.NewHoldings(db)
	history := persistence.NewHistory(db)
	assessments := persistence.NewFeeAssessments(db)
	return &api.Portfolio{
		Connector: connectinstitution.New(connections, provider, unitOfWork, time.Now, uuid.New),
		Lister:    listconnections.New(connections),
		Synchronizer: synchronizeconnection.New(synchronizeconnection.Dependencies{
			Connections: connections,
			Holdings:    holdings,
			Provider:    provider,
			UnitOfWork:  unitOfWork,
			Now:         time.Now,
			NewID:       uuid.New,
		}),
		Consolidator: consolidateportfolio.New(connections, holdings),
		Measurer:     measureperformance.New(history, selected.benchmark, time.Now),
		FeeAssessor: assessperformancefee.New(assessperformancefee.Dependencies{
			History:     history,
			Benchmark:   selected.benchmark,
			Assessments: assessments,
			Schedule:    fee.DefaultSchedule(),
			Policy:      fee.ChargingDisabled{},
			UnitOfWork:  unitOfWork,
			Now:         time.Now,
			NewID:       uuid.New,
		}),
		FeeLister:  listfeeassessments.New(assessments, fee.ChargingDisabled{}),
		Allocation: allocationFeatures[allocation](allocationDependencies{db, connections, holdings, unitOfWork}),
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
