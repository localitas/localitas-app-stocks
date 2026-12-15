package stocks

import (
	"context"
	"slices"
	"testing"
)

const idsCreatedAtMigration = "20261215-230644-000"

// Cached charts, holdings, analyst targets and financials kept before the
// migration keep everything they had, each under a new ULID and made when
// it was cached (a chart point when it was fetched, which it does not
// record: the migration's time).
func TestIDsCreatedAtMigration_KeepsCachesAndStampsThem(t *testing.T) {
	db := openCoreSQLite(t)
	migrateBetween(t, db, "", idsCreatedAtMigration)
	for _, q := range []string{
		`INSERT INTO chart_cache (symbol, interval, timestamp, open, high, low, close, volume) VALUES ('AAPL', '1d', 1690000000, 1, 2, 0.5, 1.5, 100)`,
		`INSERT INTO etf_holdings_cache (etf_symbol, symbol, name, weight, updated_at) VALUES ('VTI', 'AAPL', 'Apple', 6.5, 1700000001)`,
		`INSERT INTO analyst_cache (symbol, low, mean, median, high, num_analysts, recommendation, updated_at) VALUES ('AAPL', 150, 200, 199, 250, 40, 'buy', 1700000002)`,
		`INSERT INTO financials_cache (symbol, period_type, end_date, total_revenue, net_income, updated_at) VALUES ('AAPL', 'annual', '2025-09-30', 400, 100, 1700000003)`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	data := map[string]string{
		"chart_cache":        `SELECT symbol, interval, timestamp, open, high, low, close, volume FROM chart_cache ORDER BY symbol`,
		"etf_holdings_cache": `SELECT etf_symbol, symbol, name, weight, updated_at FROM etf_holdings_cache ORDER BY symbol`,
		"analyst_cache":      `SELECT symbol, low, mean, median, high, num_analysts, recommendation, updated_at FROM analyst_cache ORDER BY symbol`,
		"financials_cache":   `SELECT symbol, period_type, end_date, total_revenue, net_income, gross_profit, operating_income, eps_estimate, eps_actual, eps_surprise_pct, updated_at FROM financials_cache ORDER BY symbol`,
	}
	before := map[string][]string{}
	for table, q := range data {
		before[table] = rowsOf(t, db, q)
	}

	migrateBetween(t, db, idsCreatedAtMigration, "")

	for table, q := range data {
		if after := rowsOf(t, db, q); !slices.Equal(before[table], after) {
			t.Errorf("%s changed: %v, were %v", table, after, before[table])
		}
	}
	point := stamps(t, db, "chart_cache", "symbol")["AAPL"]
	requireULID(t, "chart_cache AAPL", point.id)
	if point.createdAt <= 1690000000 {
		t.Fatalf("a chart point cached before the migration made at %d, want the migration's time", point.createdAt)
	}
	requireStamps(t, db, "etf_holdings_cache", "symbol", map[string]int64{"AAPL": 1700000001})
	requireStamps(t, db, "analyst_cache", "symbol", map[string]int64{"AAPL": 1700000002})
	requireStamps(t, db, "financials_cache", "symbol", map[string]int64{"AAPL": 1700000003})

	requireNewRowStamped(t, db, "chart_cache", "symbol", "MSFT", `INSERT INTO chart_cache (symbol, interval, timestamp) VALUES ('MSFT', '1d', 1)`)
	requireNewRowStamped(t, db, "etf_holdings_cache", "symbol", "MSFT", `INSERT INTO etf_holdings_cache (etf_symbol, symbol, updated_at) VALUES ('VTI', 'MSFT', 1)`)
	requireNewRowStamped(t, db, "analyst_cache", "symbol", "MSFT", `INSERT INTO analyst_cache (symbol, updated_at) VALUES ('MSFT', 1)`)
	requireNewRowStamped(t, db, "financials_cache", "symbol", "MSFT", `INSERT INTO financials_cache (symbol, period_type, end_date, updated_at) VALUES ('MSFT', 'annual', '2025-06-30', 1)`)
}

// Caching a symbol's data again updates the cached rows in place: each keeps
// its ID and the moment it was first cached.
func TestCaches_SavingAgainKeepsIDsAndCreatedAt(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	save := func(close float64, mean float64, revenue int64, weight float64) {
		t.Helper()
		if err := s.SaveChartPoints(ctx, "AAPL", "1d", []ChartPoint{{Timestamp: 1690000000, Close: close}}); err != nil {
			t.Fatal(err)
		}
		s.SaveAnalyst(ctx, "AAPL", &AnalystTargets{Mean: mean, Recommendation: "buy"})
		s.SaveFinancials(ctx, []FinancialStatement{{Symbol: "AAPL", PeriodType: "annual", EndDate: "2025-09-30", TotalRevenue: revenue}})
		s.SaveETFHoldings(ctx, "VTI", []ETFHolding{{Symbol: "AAPL", Name: "Apple", Weight: weight}, {Symbol: "MSFT", Name: "Microsoft", Weight: 5}})
	}
	tables := map[string]string{"chart_cache": "symbol", "analyst_cache": "symbol", "financials_cache": "symbol", "etf_holdings_cache": "symbol"}
	save(1.5, 200, 400, 6.5)
	first := map[string]map[string]stamp{}
	for table, key := range tables {
		first[table] = stamps(t, s.db, table, key)
	}
	save(1.7, 210, 410, 6.9)
	for table, key := range tables {
		again := stamps(t, s.db, table, key)
		if len(again) != len(first[table]) {
			t.Fatalf("%s holds %v after caching again, held %v", table, again, first[table])
		}
		for k, st := range first[table] {
			if again[k] != st {
				t.Errorf("%s %s cached again became %+v, was %+v", table, k, again[k], st)
			}
		}
	}
	points, err := s.GetCachedChart(ctx, "AAPL", "1d")
	if err != nil || len(points) != 1 || points[0].Close != 1.7 {
		t.Fatalf("chart cached again reads %+v %v", points, err)
	}
	if a, _, err := s.GetCachedAnalyst(ctx, "AAPL"); err != nil || a.Mean != 210 {
		t.Fatalf("analyst targets cached again read %+v %v", a, err)
	}
	if f, _, err := s.GetCachedFinancials(ctx, "AAPL"); err != nil || len(f) != 1 || f[0].TotalRevenue != 410 {
		t.Fatalf("financials cached again read %+v %v", f, err)
	}
	s.SaveETFHoldings(ctx, "VTI", []ETFHolding{{Symbol: "MSFT", Name: "Microsoft", Weight: 5}})
	if h, _, err := s.GetCachedETFHoldings(ctx, "VTI"); err != nil || len(h) != 1 || h[0].Symbol != "MSFT" {
		t.Fatalf("holdings after AAPL left the ETF: %+v %v", h, err)
	}
	if got := stamps(t, s.db, "etf_holdings_cache", "symbol")["MSFT"]; got != first["etf_holdings_cache"]["MSFT"] {
		t.Fatalf("a holding kept in the ETF became %+v, was %+v", got, first["etf_holdings_cache"]["MSFT"])
	}
}
