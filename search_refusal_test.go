package stocks

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// A search Yahoo refuses, or answers with something that is not its search
// JSON, is an error saying what Yahoo answered, never an empty list: the
// symbol search test failed once with "expected results for AAPL" and
// nothing to say why, as the search swallowed Yahoo's answer.
func TestSearchSymbol_SaysWhatYahooAnswered(t *testing.T) {
	for _, c := range []struct {
		status int
		body   string
		says   string
	}{
		{http.StatusTooManyRequests, "Too Many Requests", "429"},
		{http.StatusOK, "<html>not json</html>", "not the search JSON"},
	} {
		yahooStandIn := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(c.status)
			w.Write([]byte(c.body))
		}))
		saved := yahooSearchURL
		yahooSearchURL = yahooStandIn.URL
		results, err := SearchSymbol("AAPL")
		yahooSearchURL = saved
		yahooStandIn.Close()
		if err == nil || !strings.Contains(err.Error(), c.says) || results != nil {
			t.Errorf("Yahoo answering %d %q: %v, %v; want an error saying %q", c.status, c.body, results, err, c.says)
		}
	}
}
