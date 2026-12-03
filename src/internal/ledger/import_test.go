package ledger

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	"github.com/google/uuid"

	"github.com/luigimenezes13/OpenFinance/src/internal/postgres/postgrestest"
)

// fakeProvider answers with its fields. during runs while the import waits for
// the balance.
type fakeProvider struct {
	txs            []ProviderTransaction
	txsErr         error
	balance        ProviderBalance
	balanceErr     error
	during         func()
	gotAccount     string
	gotSince       time.Time
	balanceAccount string
}

func (f *fakeProvider) Name() string { return "fake" }

func (f *fakeProvider) Transactions(_ context.Context, id string, since time.Time) ([]ProviderTransaction, error) {
	f.gotAccount, f.gotSince = id, since
	return f.txs, f.txsErr
}

func (f *fakeProvider) Balance(_ context.Context, id string) (ProviderBalance, error) {
	f.balanceAccount = id
	if f.during != nil {
		f.during()
	}
	return f.balance, f.balanceErr
}

var yesterday = time.Now().Add(-24 * time.Hour).UTC().Truncate(time.Microsecond)

func providerTx(edit func(*ProviderTransaction)) ProviderTransaction {
	p := ProviderTransaction{ID: "tx-1", Amount: -2350, Currency: "BRL", OccurredAt: yesterday, Description: "Uber"}
	if edit != nil {
		edit(&p)
	}
	return p
}

// connectedAccount returns an account in BRL of a new user, connected to
// fakeProvider, with a balance of 77 from 2000.
func connectedAccount(t *testing.T, db *sql.DB, s *Store) Account {
	t.Helper()
	a, err := s.CreateAccount(t.Context(), uuid.New(), "Conta", "checking", "BRL")
	if err != nil {
		t.Fatalf("CreateAccount() error = %v", err)
	}
	_, err = db.ExecContext(t.Context(), `
		UPDATE accounts SET source_provider = 'fake', source_provider_account_id = $1::text,
			balance_amount = 77, balance_as_of = '2000-01-01Z'
		WHERE id = $1::uuid`, a.ID.String())
	if err != nil {
		t.Fatalf("connect the account: %v", err)
	}
	return a
}

func TestImport(t *testing.T) {
	db := postgrestest.New(t)
	s := NewStore(db)
	a := connectedAccount(t, db, s)
	p := &fakeProvider{
		txs: []ProviderTransaction{
			providerTx(nil),
			providerTx(func(p *ProviderTransaction) {
				p.ID, p.Pending, p.OccurredAt = "tx-2", true, time.Now().Add(time.Hour)
			}),
		},
		balance: ProviderBalance{Amount: -500, Currency: "BRL", AsOf: yesterday},
	}

	got, err := s.Import(t.Context(), p, a.UserID, a.ID, yesterday)
	if err != nil {
		t.Fatalf("Import() error = %v, want nil", err)
	}

	if want := a.ID.String(); p.gotAccount != want || p.balanceAccount != want || !p.gotSince.Equal(yesterday) {
		t.Errorf("provider got accounts %q and %q since %v, want %q since %v", p.gotAccount, p.balanceAccount, p.gotSince, want, yesterday)
	}
	if len(got.Transactions) != 1 || got.Balance != p.balance || !got.BalanceApplied {
		t.Fatalf("Import() = %+v, want the settled transaction and the balance applied", got)
	}
	want := Transaction{
		ID: got.Transactions[0].ID, UserID: a.UserID, AccountID: a.ID, Amount: -2350, Currency: "BRL",
		OccurredAt: yesterday, Description: "Uber", Provider: "fake", ProviderTransactionID: "tx-1",
	}
	stored, err := s.Transactions(t.Context(), a.UserID, Filter{}, Page{})
	if err != nil {
		t.Fatalf("Transactions() error = %v, want nil", err)
	}
	if diff := cmp.Diff([]Transaction{want}, stored); diff != "" {
		t.Errorf("stored transactions (-want +got):\n%s", diff)
	}
	if b, at := balance(t, s, a); b != -500 || !at.Equal(yesterday) {
		t.Errorf("balance = %d at %v, want -500 at %v", b, at, yesterday)
	}
}

func TestImportBalanceOrder(t *testing.T) {
	db := postgrestest.New(t)
	s := NewStore(db)
	a := connectedAccount(t, db, s)
	tests := []struct {
		name    string
		asOf    time.Time
		amount  int64
		applied bool
		want    int64
	}{
		{"newer", yesterday, 1, true, 1},
		{"same instant", yesterday, 2, true, 2},
		{"older", yesterday.Add(-time.Microsecond), 3, false, 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := &fakeProvider{balance: ProviderBalance{Amount: tt.amount, Currency: "BRL", AsOf: tt.asOf}}
			got, err := s.Import(t.Context(), p, a.UserID, a.ID, time.Time{})
			if err != nil || got.BalanceApplied != tt.applied {
				t.Fatalf("Import() applied = %t, %v, want %t, nil", got.BalanceApplied, err, tt.applied)
			}
			if b, _ := balance(t, s, a); b != tt.want {
				t.Errorf("balance = %d, want %d", b, tt.want)
			}
		})
	}
}

func TestImportStoresNothingAfterAnError(t *testing.T) {
	db := postgrestest.New(t)
	s := NewStore(db)
	a := connectedAccount(t, db, s)
	failed := errors.New("failed")
	brl := ProviderBalance{Amount: 1, Currency: "BRL", AsOf: yesterday}
	tests := []struct {
		name string
		p    *fakeProvider
		want error // nil for an error of the database
	}{
		{"transactions fail", &fakeProvider{txsErr: failed, balance: brl}, failed},
		{"balance fails", &fakeProvider{balanceErr: failed}, failed},
		{"balance in another currency", &fakeProvider{balance: ProviderBalance{Amount: 1, Currency: "USD", AsOf: yesterday}}, ErrAccountCurrency},
		{"transaction in another currency", badTx(func(p *ProviderTransaction) { p.Currency = "USD" }), ErrAccountCurrency},
		{"transaction without id", badTx(func(p *ProviderTransaction) { p.ID = " " }), ErrExternalRef},
		{"transaction without amount", badTx(func(p *ProviderTransaction) { p.Amount = 0 }), ErrZeroAmount},
		{"transaction without description", badTx(func(p *ProviderTransaction) { p.Description = " " }), ErrDescription},
		{"transaction without date", badTx(func(p *ProviderTransaction) { p.OccurredAt = time.Time{} }), ErrOccurredAt},
		{"settled transaction in the future", badTx(func(p *ProviderTransaction) { p.OccurredAt = time.Now().Add(time.Hour) }), ErrOccurredAt},
		{"transaction that the database refuses", badTx(func(p *ProviderTransaction) { p.Description = "a\x00b" }), nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := s.Import(t.Context(), tt.p, a.UserID, a.ID, time.Time{})
			if err == nil || tt.want != nil && !errors.Is(err, tt.want) {
				t.Errorf("Import() error = %v, want %v", err, tt.want)
			}
			txs, err := s.Transactions(t.Context(), a.UserID, Filter{}, Page{})
			if err != nil || len(txs) != 0 {
				t.Errorf("Transactions() = %v, %v, want none, nil", txs, err)
			}
			if b, _ := balance(t, s, a); b != 77 {
				t.Errorf("balance = %d, want 77", b)
			}
		})
	}
}

// badTx returns a provider with a good transaction before the edited one.
func badTx(edit func(*ProviderTransaction)) *fakeProvider {
	return &fakeProvider{
		txs:     []ProviderTransaction{providerTx(nil), providerTx(edit)},
		balance: ProviderBalance{Amount: 1, Currency: "BRL", AsOf: yesterday},
	}
}

func TestRenameAccountDuringImport(t *testing.T) {
	db := postgrestest.New(t)
	s := NewStore(db)
	a := connectedAccount(t, db, s)
	p := &fakeProvider{balance: ProviderBalance{Amount: 1, Currency: "BRL", AsOf: yesterday}}
	p.during = func() {
		if _, err := s.RenameAccount(t.Context(), a.UserID, a.ID, "Nova"); err != nil {
			t.Errorf("RenameAccount(Nova) error = %v, want nil", err)
		}
	}

	if _, err := s.Import(t.Context(), p, a.UserID, a.ID, time.Time{}); err != nil {
		t.Fatalf("Import() error = %v, want nil", err)
	}

	got, err := s.Account(t.Context(), a.UserID, a.ID)
	if err != nil || got.Name != "Nova" || got.Balance != 1 {
		t.Errorf("Account() = %q with %d, %v, want Nova with 1, nil", got.Name, got.Balance, err)
	}
}

func balance(t *testing.T, s *Store, a Account) (int64, time.Time) {
	t.Helper()
	got, err := s.Account(t.Context(), a.UserID, a.ID)
	if err != nil {
		t.Fatalf("Account() error = %v", err)
	}
	return got.Balance, got.BalanceAsOf
}
