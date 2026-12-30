package stocks

import (
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/localitas/localitas-go/assettest"
)

// The app loads nothing from another host: no template, script or Go file
// names one, each static/ path named is a file it embeds, and each vendored
// library sits beside its license at its version.
func TestAssets_NothingLoadsFromAnotherHost(t *testing.T) {
	assettest.NoExternalLoads(t, ".")
	assettest.StaticPathsExist(t, ".")
	assettest.LibrariesLicensed(t, staticFS)
}

func serveStocks(t *testing.T, base string) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	(&App{BasePath: base}).RegisterRoutes(mux)
	srv := httptest.NewServer(http.StripPrefix(strings.TrimSuffix(base, "/"), mux))
	t.Cleanup(srv.Close)
	return srv
}

// The index page, served by the app's routes under core's proxy prefix,
// loads every script and stylesheet from the app.
func TestAssets_TheIndexPageLoadsOnlyFromTheApp(t *testing.T) {
	const base = "/apps/ext/stocks/"
	srv := serveStocks(t, base)
	resp, err := srv.Client().Get(srv.URL + base)
	if err != nil {
		t.Fatal(err)
	}
	page, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET %s: %d", base, resp.StatusCode)
	}
	loaded := assettest.PageLoadsOnlyFrom(t, srv.Client(), srv.URL, base, string(page), staticFS)
	for _, want := range []string{
		"static/lib/echarts@5.6.0/echarts.min.js",
		"static/lib/lucide@1.96.0/lucide.min.js",
		"static/lib/tailwindcss@2.2.19/tailwind.min.css",
	} {
		if !slices.Contains(loaded, want) {
			t.Errorf("the page does not load %s from the app; it loads %v", want, loaded)
		}
	}
}

// The chart widget is shown in core's chat page, not under the app's
// <base href>: it loads the app's own ECharts by the app's base path.
func TestAssets_TheChartWidgetLoadsTheAppsECharts(t *testing.T) {
	const base = "/apps/ext/stocks/"
	srv := serveStocks(t, base)
	widget := renderChartWidget(base, []string{"AAPL"}, map[string][]ChartPoint{"AAPL": {{Timestamp: 1700000000, Open: 1, High: 2, Low: 1, Close: 2, Volume: 100}}}, "1mo")
	want := base + echartsFile
	if !strings.Contains(widget, `s.src = "`+want+`";`) {
		t.Fatalf("the widget does not load %s:\n%s", want, widget)
	}
	loaded := assettest.PageLoadsOnlyFrom(t, srv.Client(), srv.URL, base, `<script>s.src = '`+want+`';</script>`, staticFS)
	if !slices.Equal(loaded, []string{echartsFile}) {
		t.Fatalf("the widget's ECharts: fetched %v", loaded)
	}
	if n := len(assettest.ExternalLoads(widget)); n != 0 {
		t.Fatalf("the widget loads %d files from another host", n)
	}
}
