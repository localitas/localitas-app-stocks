package stocks

import (
	"context"
	"testing"
)

// newTestStore is the app's store on a database its own migrations made.
func newTestStore(t *testing.T) *Store {
	t.Helper()
	db := openCoreSQLite(t)
	migrateBetween(t, db, "", "")
	return NewStore(db)
}

func TestListAllPortfolios(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()

	_, err := store.CreatePortfolio(ctx, "user-aaa", "Tech Stocks")
	if err != nil {
		t.Fatal(err)
	}
	_, err = store.CreatePortfolio(ctx, "user-bbb", "Dividend Portfolio")
	if err != nil {
		t.Fatal(err)
	}
	_, err = store.CreatePortfolio(ctx, "user-ccc", "Growth Fund")
	if err != nil {
		t.Fatal(err)
	}

	all, err := store.ListAllPortfolios(ctx)
	if err != nil {
		t.Fatal(err)
	}

	if len(all) != 3 {
		t.Fatalf("expected 3 portfolios, got %d", len(all))
	}

	names := make(map[string]bool)
	for _, p := range all {
		names[p.Name] = true
	}
	for _, want := range []string{"Tech Stocks", "Dividend Portfolio", "Growth Fund"} {
		if !names[want] {
			t.Errorf("expected portfolio %q in results", want)
		}
	}
}

func TestListAllPortfolios_Empty(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()

	all, err := store.ListAllPortfolios(ctx)
	if err != nil {
		t.Fatal(err)
	}

	if len(all) != 0 {
		t.Errorf("expected 0 portfolios, got %d", len(all))
	}
}
