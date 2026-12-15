package stocks

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/oklog/ulid/v2"
)

const DatabaseName = "stocks"

// ErrNotFound is returned for a portfolio or holding that does not exist or
// belongs to another user: the two are indistinguishable to the caller.
var ErrNotFound = errors.New("not found")

const ownedPortfolios = "SELECT id FROM portfolios WHERE user_id = ?"

type Store struct {
	db *sql.DB
}

func NewStore(db *sql.DB) *Store { return &Store{db: db} }

func OpenStore(coreURL, dbID, token string) (*Store, error) {
	dsn := fmt.Sprintf("%s?database_id=%s&token=%s", coreURL, dbID, token)
	db, err := sql.Open("localitas", dsn)
	if err != nil {
		return nil, err
	}
	return NewStore(db), nil
}

func (s *Store) Close() error { return s.db.Close() }

func (s *Store) CreatePortfolio(ctx context.Context, userID, name string) (*Portfolio, error) {
	id := newID()
	now := time.Now().UTC().Unix()
	_, err := s.db.ExecContext(ctx, "INSERT INTO portfolios (id, user_id, name, sort_order, created_at, updated_at) VALUES (?, ?, ?, 0, ?, ?)", id, userID, name, now, now)
	if err != nil {
		return nil, err
	}
	return &Portfolio{ID: id, Name: name, CreatedAt: time.Unix(now, 0), UpdatedAt: time.Unix(now, 0)}, nil
}

func (s *Store) ListPortfolios(ctx context.Context, userID string) ([]*Portfolio, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT id, name, sort_order, created_at, updated_at FROM portfolios WHERE user_id = ? ORDER BY sort_order, name", userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]*Portfolio, 0)
	for rows.Next() {
		var p Portfolio
		var createdAt, updatedAt int64
		if err := rows.Scan(&p.ID, &p.Name, &p.SortOrder, &createdAt, &updatedAt); err != nil {
			return nil, err
		}
		p.CreatedAt = time.Unix(createdAt, 0)
		p.UpdatedAt = time.Unix(updatedAt, 0)
		out = append(out, &p)
	}
	return out, nil
}

func (s *Store) ListAllPortfolios(ctx context.Context) ([]*Portfolio, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT id, name, sort_order, created_at, updated_at FROM portfolios ORDER BY name")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]*Portfolio, 0)
	for rows.Next() {
		var p Portfolio
		var createdAt, updatedAt int64
		if err := rows.Scan(&p.ID, &p.Name, &p.SortOrder, &createdAt, &updatedAt); err != nil {
			return nil, err
		}
		p.CreatedAt = time.Unix(createdAt, 0)
		p.UpdatedAt = time.Unix(updatedAt, 0)
		out = append(out, &p)
	}
	return out, nil
}

func requireOneRow(res sql.Result, err error) error {
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// OwnsPortfolio reports whether userID owns portfolio id.
func (s *Store) OwnsPortfolio(ctx context.Context, userID, id string) error {
	var found string
	err := s.db.QueryRowContext(ctx, "SELECT id FROM portfolios WHERE id = ? AND user_id = ?", id, userID).Scan(&found)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	return err
}

func (s *Store) UpdatePortfolio(ctx context.Context, userID, id, name string) error {
	now := time.Now().UTC().Unix()
	res, err := s.db.ExecContext(ctx, "UPDATE portfolios SET name=?, updated_at=? WHERE id=? AND user_id=?", name, now, id, userID)
	return requireOneRow(res, err)
}

// DeletePortfolio removes userID's portfolio id and its holdings together.
func (s *Store) DeletePortfolio(ctx context.Context, userID, id string) error {
	if err := s.OwnsPortfolio(ctx, userID, id); err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM holdings WHERE portfolio_id = ?", id); err != nil {
		tx.Rollback()
		return err
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM portfolios WHERE id = ? AND user_id = ?", id, userID); err != nil {
		tx.Rollback()
		return err
	}
	return tx.Commit()
}

// AddHolding adds symbol to userID's portfolio.
func (s *Store) AddHolding(ctx context.Context, userID, portfolioID, symbol string) (*Holding, error) {
	if err := s.OwnsPortfolio(ctx, userID, portfolioID); err != nil {
		return nil, err
	}
	id := newID()
	now := time.Now().UTC().Unix()
	sortPos := time.Now().UTC().UnixNano()
	_, err := s.db.ExecContext(ctx, `INSERT INTO holdings (id, portfolio_id, symbol, shares, cost_basis, allocation_pct, sort_position, created_at, updated_at) VALUES (?, ?, ?, 0, 0, 0, ?, ?, ?)
		ON CONFLICT(portfolio_id, symbol) DO NOTHING`,
		id, portfolioID, symbol, sortPos, now, now)
	if err != nil {
		return nil, err
	}
	return &Holding{ID: id, PortfolioID: portfolioID, Symbol: symbol, CreatedAt: time.Unix(now, 0), UpdatedAt: time.Unix(now, 0)}, nil
}

// ListHoldings returns the holdings of userID's portfolio.
func (s *Store) ListHoldings(ctx context.Context, userID, portfolioID string) ([]*Holding, error) {
	if err := s.OwnsPortfolio(ctx, userID, portfolioID); err != nil {
		return nil, err
	}
	return s.listPortfolioHoldings(ctx, portfolioID)
}

func (s *Store) listPortfolioHoldings(ctx context.Context, portfolioID string) ([]*Holding, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT id, portfolio_id, symbol, COALESCE(allocation_pct,0), COALESCE(sort_position,0), created_at, updated_at FROM holdings WHERE portfolio_id = ? ORDER BY sort_position ASC, symbol ASC", portfolioID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]*Holding, 0)
	for rows.Next() {
		var h Holding
		var createdAt, updatedAt int64
		if err := rows.Scan(&h.ID, &h.PortfolioID, &h.Symbol, &h.AllocationPct, &h.SortPosition, &createdAt, &updatedAt); err != nil {
			return nil, err
		}
		h.CreatedAt = time.Unix(createdAt, 0)
		h.UpdatedAt = time.Unix(updatedAt, 0)
		out = append(out, &h)
	}
	return out, rows.Err()
}

func (s *Store) UpdateSortPosition(ctx context.Context, userID, id string, position int64) error {
	res, err := s.db.ExecContext(ctx, "UPDATE holdings SET sort_position=? WHERE id=? AND portfolio_id IN ("+ownedPortfolios+")", position, id, userID)
	return requireOneRow(res, err)
}

func (s *Store) UpdateHolding(ctx context.Context, userID, id string, allocationPct float64) error {
	now := time.Now().UTC().Unix()
	res, err := s.db.ExecContext(ctx, "UPDATE holdings SET allocation_pct=?, updated_at=? WHERE id=? AND portfolio_id IN ("+ownedPortfolios+")", allocationPct, now, id, userID)
	return requireOneRow(res, err)
}

func (s *Store) DeleteHolding(ctx context.Context, userID, id string) error {
	res, err := s.db.ExecContext(ctx, "DELETE FROM holdings WHERE id = ? AND portfolio_id IN ("+ownedPortfolios+")", id, userID)
	return requireOneRow(res, err)
}

func (s *Store) GetAllSymbols(ctx context.Context) ([]string, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT DISTINCT symbol FROM holdings ORDER BY symbol")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var symbols []string
	for rows.Next() {
		var s string
		rows.Scan(&s)
		symbols = append(symbols, s)
	}
	return symbols, nil
}

func (s *Store) GetCachedFinancials(ctx context.Context, symbol string) ([]FinancialStatement, int64, error) {
	var updatedAt int64
	s.db.QueryRowContext(ctx, "SELECT COALESCE(MAX(updated_at),0) FROM financials_cache WHERE symbol = ?", symbol).Scan(&updatedAt)
	if updatedAt == 0 {
		return nil, 0, nil
	}
	rows, err := s.db.QueryContext(ctx, "SELECT symbol, period_type, end_date, total_revenue, net_income, gross_profit, operating_income, eps_estimate, eps_actual, eps_surprise_pct FROM financials_cache WHERE symbol = ? ORDER BY period_type, end_date DESC", symbol)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	var stmts []FinancialStatement
	for rows.Next() {
		var f FinancialStatement
		rows.Scan(&f.Symbol, &f.PeriodType, &f.EndDate, &f.TotalRevenue, &f.NetIncome, &f.GrossProfit, &f.OperatingIncome, &f.EpsEstimate, &f.EpsActual, &f.EpsSurprisePct)
		stmts = append(stmts, f)
	}
	return stmts, updatedAt, nil
}

func (s *Store) SaveFinancials(ctx context.Context, stmts []FinancialStatement) {
	now := time.Now().UTC().Unix()
	for _, f := range stmts {
		s.db.ExecContext(ctx, `INSERT INTO financials_cache (symbol, period_type, end_date, total_revenue, net_income, gross_profit, operating_income, eps_estimate, eps_actual, eps_surprise_pct, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT(symbol, period_type, end_date) DO UPDATE SET total_revenue = excluded.total_revenue, net_income = excluded.net_income,
				gross_profit = excluded.gross_profit, operating_income = excluded.operating_income, eps_estimate = excluded.eps_estimate,
				eps_actual = excluded.eps_actual, eps_surprise_pct = excluded.eps_surprise_pct, updated_at = excluded.updated_at`,
			f.Symbol, f.PeriodType, f.EndDate, f.TotalRevenue, f.NetIncome, f.GrossProfit, f.OperatingIncome, f.EpsEstimate, f.EpsActual, f.EpsSurprisePct, now)
	}
}

func (s *Store) GetCachedETFHoldings(ctx context.Context, etfSymbol string) ([]ETFHolding, int64, error) {
	var updatedAt int64
	s.db.QueryRowContext(ctx, "SELECT COALESCE(MAX(updated_at),0) FROM etf_holdings_cache WHERE etf_symbol = ?", etfSymbol).Scan(&updatedAt)
	if updatedAt == 0 {
		return nil, 0, nil
	}
	rows, err := s.db.QueryContext(ctx, "SELECT symbol, name, weight FROM etf_holdings_cache WHERE etf_symbol = ? ORDER BY weight DESC", etfSymbol)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	var holdings []ETFHolding
	for rows.Next() {
		var h ETFHolding
		rows.Scan(&h.Symbol, &h.Name, &h.Weight)
		holdings = append(holdings, h)
	}
	return holdings, updatedAt, nil
}

// SaveETFHoldings caches etfSymbol's holdings: a holding cached before is
// updated in place, keeping its ID and creation time, and one no longer
// held is removed.
func (s *Store) SaveETFHoldings(ctx context.Context, etfSymbol string, holdings []ETFHolding) {
	now := time.Now().UTC().Unix()
	held := make([]string, 0, len(holdings))
	for _, h := range holdings {
		s.db.ExecContext(ctx, `INSERT INTO etf_holdings_cache (etf_symbol, symbol, name, weight, updated_at) VALUES (?, ?, ?, ?, ?)
			ON CONFLICT(etf_symbol, symbol) DO UPDATE SET name = excluded.name, weight = excluded.weight, updated_at = excluded.updated_at`,
			etfSymbol, h.Symbol, h.Name, h.Weight, now)
		held = append(held, h.Symbol)
	}
	symbols, _ := json.Marshal(held)
	s.db.ExecContext(ctx, "DELETE FROM etf_holdings_cache WHERE etf_symbol = ? AND symbol NOT IN (SELECT value FROM json_each(?))", etfSymbol, string(symbols))
}

func (s *Store) GetCachedAnalyst(ctx context.Context, symbol string) (*AnalystTargets, int64, error) {
	var t AnalystTargets
	var updatedAt int64
	err := s.db.QueryRowContext(ctx, "SELECT low, mean, median, high, num_analysts, recommendation, updated_at FROM analyst_cache WHERE symbol = ?", symbol).
		Scan(&t.Low, &t.Mean, &t.Median, &t.High, &t.NumberOfAnalysts, &t.Recommendation, &updatedAt)
	if err != nil {
		return nil, 0, err
	}
	return &t, updatedAt, nil
}

func (s *Store) SaveAnalyst(ctx context.Context, symbol string, t *AnalystTargets) {
	now := time.Now().UTC().Unix()
	s.db.ExecContext(ctx, `INSERT INTO analyst_cache (symbol, low, mean, median, high, num_analysts, recommendation, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(symbol) DO UPDATE SET low = excluded.low, mean = excluded.mean, median = excluded.median, high = excluded.high,
			num_analysts = excluded.num_analysts, recommendation = excluded.recommendation, updated_at = excluded.updated_at`,
		symbol, t.Low, t.Mean, t.Median, t.High, t.NumberOfAnalysts, t.Recommendation, now)
}

func (s *Store) GetCachedChart(ctx context.Context, symbol, interval string) ([]ChartPoint, error) {
	rows, err := s.db.QueryContext(ctx,
		"SELECT timestamp, open, high, low, close, volume FROM chart_cache WHERE symbol = ? AND interval = ? ORDER BY timestamp ASC",
		symbol, interval)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var points []ChartPoint
	for rows.Next() {
		var p ChartPoint
		rows.Scan(&p.Timestamp, &p.Open, &p.High, &p.Low, &p.Close, &p.Volume)
		points = append(points, p)
	}
	return points, nil
}

func (s *Store) GetLastCachedTimestamp(ctx context.Context, symbol, interval string) int64 {
	var ts int64
	s.db.QueryRowContext(ctx, "SELECT COALESCE(MAX(timestamp),0) FROM chart_cache WHERE symbol = ? AND interval = ?", symbol, interval).Scan(&ts)
	return ts
}

func (s *Store) SaveChartPoints(ctx context.Context, symbol, interval string, points []ChartPoint) error {
	for _, p := range points {
		s.db.ExecContext(ctx,
			`INSERT INTO chart_cache (symbol, interval, timestamp, open, high, low, close, volume) VALUES (?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT(symbol, interval, timestamp) DO UPDATE SET open = excluded.open, high = excluded.high, low = excluded.low,
				close = excluded.close, volume = excluded.volume`,
			symbol, interval, p.Timestamp, p.Open, p.High, p.Low, p.Close, p.Volume)
	}
	return nil
}

func newID() string {
	return ulid.Make().String()
}
