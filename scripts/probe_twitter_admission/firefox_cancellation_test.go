// Real Firefox cancellation checks exercise the production wrapper without credentials or public network.
package admissionprobe

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/vedantadhobley/found-footy/internal/twitter"
)

// TestFirefoxPageCancellation proves the production wrapper interrupts driver
// work while a second page in the same persistent browser remains usable.
func TestFirefoxPageCancellation(t *testing.T) {
	if testing.Short() || os.Getenv("FF038_DISPOSABLE_BROWSER") != "1" {
		t.Skip("requires a disposable, network-isolated pinned Twitter image")
	}
	navigating, evaluating := make(chan struct{}), make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/blocked":
			close(navigating)
			<-r.Context().Done()
		case "/evaluating":
			close(evaluating)
		default:
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte("<!doctype html><title>Cancellation fixture</title>"))
		}
	}))
	defer srv.Close()
	browser, err := twitter.NewBrowser(twitter.NewBrowserOptions{ProfileDir: t.TempDir(), Headless: true})
	require.NoError(t, err)
	defer func() { require.NoError(t, browser.Close()) }()
	healthy, err := browser.Navigate(context.Background(), srv.URL, 5*time.Second, nil)
	require.NoError(t, err)
	defer func() { require.NoError(t, healthy.Close()) }()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	finished := make(chan error, 1)
	go func() {
		page, err := browser.Navigate(ctx, srv.URL+"/blocked", 15*time.Second, nil)
		if page != nil {
			_ = page.Close()
		}
		finished <- err
	}()
	waitFirefoxSignal(t, navigating, "blocked navigation")
	cancel()
	select {
	case err := <-finished:
		require.ErrorIs(t, err, context.Canceled)
	case <-time.After(3 * time.Second):
		t.Fatal("cancellation did not interrupt real Firefox navigation")
	}
	value, err := healthy.Evaluate("40 + 2")
	require.NoError(t, err)
	require.EqualValues(t, 42, value)

	workCtx, cancelWork := context.WithCancel(context.Background())
	defer cancelWork()
	working, err := browser.Navigate(workCtx, srv.URL, 5*time.Second, nil)
	require.NoError(t, err)
	defer func() { require.NoError(t, working.Close()) }()
	go func() {
		_, err := working.Evaluate(`() => new Promise(() => { void fetch('/evaluating'); })`)
		finished <- err
	}()
	waitFirefoxSignal(t, evaluating, "post-navigation page work")
	cancelWork()
	select {
	case err := <-finished:
		require.Error(t, err)
	case <-time.After(3 * time.Second):
		t.Fatal("cancellation did not interrupt real Firefox page work")
	}
	_, err = healthy.Evaluate("40 + 2")
	require.NoError(t, err, "canceling another request must not close the browser or healthy page")
	t.Log("real_firefox_navigation_and_extraction_cancellation_page_isolation=passed")
}

// waitFirefoxSignal bounds fixture synchronization without polling or fixed sleeps.
func waitFirefoxSignal(t *testing.T, signal <-chan struct{}, description string) {
	t.Helper()
	select {
	case <-signal:
	case <-time.After(5 * time.Second):
		t.Fatalf("real Firefox never reached %s", description)
	}
}
