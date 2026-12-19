// main_test.go — process-boundary tests for the Twitter HTTP server and its
// critical Firefox child without starting either real process.
package main

import (
	"errors"
	"net/http"
	"testing"
)

func TestWaitForBrowserOrServer_BrowserExitIsFatal(t *testing.T) {
	browserDone := make(chan struct{})
	serverDone := make(chan error)
	close(browserDone)

	err := waitForBrowserOrServer(browserDone, serverDone)
	if !errors.Is(err, errBrowserFailed) {
		t.Fatalf("error = %v, want browser-failed sentinel", err)
	}
}

func TestWaitForBrowserOrServer_ServerResultWins(t *testing.T) {
	browserDone := make(chan struct{})
	serverDone := make(chan error, 1)
	serverDone <- http.ErrServerClosed
	if err := waitForBrowserOrServer(browserDone, serverDone); err != nil {
		t.Fatalf("graceful server close = %v, want nil", err)
	}
}
