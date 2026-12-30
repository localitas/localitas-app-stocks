package stocks

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/oklog/ulid/v2"
)

// assertULIDsInCreationOrder fails unless every id is a ULID and the ids,
// listed in the order they were made, are strictly increasing: distinct, and
// sorting them gives creation order.
func assertULIDsInCreationOrder(t *testing.T, kind string, ids []string) {
	t.Helper()
	if len(ids) == 0 {
		t.Fatalf("no %s ids", kind)
	}
	for i, id := range ids {
		if _, err := ulid.ParseStrict(id); err != nil {
			t.Fatalf("%s id %q is not a ULID: %v", kind, id, err)
		}
		if i > 0 && ids[i-1] >= id {
			t.Fatalf("%s ids out of creation order or repeated: %q then %q", kind, ids[i-1], id)
		}
	}
}

// Portfolios and holdings made back to back get distinct ULIDs that sort in
// the order they were made.
func TestStore_RecordIDsAreULIDsInCreationOrder(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()

	var portfolioIDs, holdingIDs []string
	for i := range 50 {
		p, err := s.CreatePortfolio(ctx, "alice", fmt.Sprintf("Portfolio %d", i))
		if err != nil {
			t.Fatal(err)
		}
		portfolioIDs = append(portfolioIDs, p.ID)
	}
	for i := range 50 {
		h, err := s.AddHolding(ctx, "alice", portfolioIDs[0], fmt.Sprintf("SYM%d", i))
		if err != nil {
			t.Fatal(err)
		}
		holdingIDs = append(holdingIDs, h.ID)
	}
	assertULIDsInCreationOrder(t, "portfolio", portfolioIDs)
	assertULIDsInCreationOrder(t, "holding", holdingIDs)

	listed, err := s.ListHoldings(ctx, "alice", portfolioIDs[0])
	if err != nil {
		t.Fatal(err)
	}
	stored := make(map[string]bool, len(listed))
	for _, h := range listed {
		stored[h.ID] = true
	}
	for _, id := range holdingIDs {
		if !stored[id] {
			t.Fatalf("holding %s was not stored under the id AddHolding returned", id)
		}
	}
}

var chartUIDPattern = regexp.MustCompile(`id="stk-chart-(stk-[0-9a-z]+)"`)

// Every chart widget rendered, even many in one instant, gets its own DOM id:
// stk- and a lowercase ULID.
func TestRenderChartWidget_DOMIDsAreUnique(t *testing.T) {
	data := map[string][]ChartPoint{"AAPL": {{Timestamp: 1700000000, Open: 1, High: 2, Low: 1, Close: 2, Volume: 100}}}
	const n = 2000
	seen := make(map[string]bool, n)
	for range n {
		html := renderChartWidget("/apps/ext/stocks/", []string{"AAPL"}, data, "1mo")
		m := chartUIDPattern.FindStringSubmatch(html)
		if m == nil {
			t.Fatalf("no chart DOM id in widget: %s", html)
		}
		uid := m[1]
		if seen[uid] {
			t.Fatalf("DOM id %q rendered twice", uid)
		}
		seen[uid] = true
		if _, err := ulid.ParseStrict(strings.TrimPrefix(uid, "stk-")); err != nil {
			t.Fatalf("DOM id %q is not stk- and a ULID: %v", uid, err)
		}
	}
}
