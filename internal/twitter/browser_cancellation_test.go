// Browser cancellation tests keep request cleanup page-local and race-safe without Firefox.
package twitter

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mxschmitt/playwright-go"
	"github.com/stretchr/testify/require"
)

// cancellationContext permits only page creation; shared-context cleanup would panic.
type cancellationContext struct {
	playwright.BrowserContext
	page    *cancellationPage
	created int
}

// NewPage returns one isolated test page and counts work before cancellation.
func (c *cancellationContext) NewPage() (playwright.Page, error) {
	c.created++
	return c.page, nil
}

// cancellationPage blocks selected driver calls until its own Close interrupts them.
type cancellationPage struct {
	playwright.Page
	gotoEntered chan struct{}
	evalEntered chan struct{}
	closed      chan struct{}
	closeOnce   sync.Once
	closeCalls  atomic.Int32
	blockGoto   bool
	observed    bool
}

// Goto fails if observers were not installed before the first request could start.
func (p *cancellationPage) Goto(string, ...playwright.PageGotoOptions) (playwright.Response, error) {
	if !p.observed {
		return nil, errors.New("navigation started before observer registration")
	}
	close(p.gotoEntered)
	if p.blockGoto {
		<-p.closed
		return nil, errors.New("synthetic navigation interrupted by page close")
	}
	return nil, nil
}

// Evaluate represents any page work remaining after successful navigation.
func (p *cancellationPage) Evaluate(string, ...any) (any, error) {
	close(p.evalEntered)
	<-p.closed
	return nil, errors.New("synthetic extraction interrupted by page close")
}

// Close interrupts only this page and exposes duplicate underlying cleanup.
func (p *cancellationPage) Close(...playwright.PageCloseOptions) error {
	p.closeCalls.Add(1)
	p.closeOnce.Do(func() { close(p.closed) })
	return nil
}

// newCancellationPage owns no browser process or external state.
func newCancellationPage() *cancellationPage {
	return &cancellationPage{gotoEntered: make(chan struct{}), evalEntered: make(chan struct{}), closed: make(chan struct{})}
}

// TestNavigateCanceledBeforePageCreation avoids starting browser work for an expired caller.
func TestNavigateCanceledBeforePageCreation(t *testing.T) {
	bctx := &cancellationContext{}
	browser := &Browser{ctx: bctx}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	page, err := browser.Navigate(ctx, "https://fixture.invalid/search", time.Second, nil)
	require.ErrorIs(t, err, context.Canceled)
	require.Nil(t, page)
	require.Zero(t, bctx.created)
}

// TestNavigateSetupFailure cannot fall back to a page with unbounded preloads.
func TestNavigateSetupFailure(t *testing.T) {
	page := newCancellationPage()
	browser := &Browser{ctx: &cancellationContext{page: page}}
	setupErr := errors.New("synthetic setup failure")
	bound, err := browser.Navigate(t.Context(), "https://fixture.invalid/search", time.Second,
		func(playwright.Page) error { page.observed = true; return setupErr })
	require.ErrorIs(t, err, setupErr)
	require.Nil(t, bound)
	require.EqualValues(t, 1, page.closeCalls.Load())
	select {
	case <-page.gotoEntered:
		t.Fatal("navigation after setup failure")
	default:
	}
}

// TestNavigateCancellationClosesOnlyItsPage interrupts an in-flight Goto rather than Firefox.
func TestNavigateCancellationClosesOnlyItsPage(t *testing.T) {
	page := newCancellationPage()
	page.blockGoto = true
	browser := &Browser{ctx: &cancellationContext{page: page}}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() {
		result, err := browser.Navigate(ctx, "https://fixture.invalid/search", time.Minute,
			func(playwright.Page) error { page.observed = true; return nil })
		if result != nil {
			done <- errors.New("canceled navigation returned a live page")
			return
		}
		done <- err
	}()
	select {
	case <-page.gotoEntered:
	case <-time.After(time.Second):
		t.Fatal("navigation never started")
	}
	cancel()
	select {
	case err := <-done:
		require.ErrorIs(t, err, context.Canceled)
	case <-time.After(time.Second):
		t.Fatal("cancellation did not interrupt navigation")
	}
	require.EqualValues(t, 1, page.closeCalls.Load())
}

// TestNavigateCancellationStillOwnsExtraction keeps the watcher after Navigate returns.
func TestNavigateCancellationStillOwnsExtraction(t *testing.T) {
	page := newCancellationPage()
	browser := &Browser{ctx: &cancellationContext{page: page}}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	bound, err := browser.Navigate(ctx, "https://fixture.invalid/search", time.Second,
		func(playwright.Page) error { page.observed = true; return nil })
	require.NoError(t, err)
	done := make(chan error, 1)
	go func() { _, err := bound.Evaluate("synthetic extraction"); done <- err }()
	select {
	case <-page.evalEntered:
	case <-time.After(time.Second):
		t.Fatal("extraction never started")
	}
	cancel()
	select {
	case err := <-done:
		require.Error(t, err)
	case <-time.After(time.Second):
		t.Fatal("cancellation did not interrupt extraction")
	}
	require.NoError(t, bound.Close())
	require.EqualValues(t, 1, page.closeCalls.Load())
}

// TestContextPageNormalCloseUnregistersWatcher leaves no request callback attached to a healthy page.
func TestContextPageNormalCloseUnregistersWatcher(t *testing.T) {
	page := newCancellationPage()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	bound := bindPageContext(ctx, page)
	require.NoError(t, bound.Close())
	require.False(t, bound.stopWatching(), "normal cleanup must already have removed the watcher")
	cancel()
	require.NoError(t, bound.Close())
	require.EqualValues(t, 1, page.closeCalls.Load())
}

// TestContextPageCancellationCleanupRace closes once when caller cleanup races watcher execution.
func TestContextPageCancellationCleanupRace(t *testing.T) {
	for range 100 {
		page := newCancellationPage()
		ctx, cancel := context.WithCancel(context.Background())
		bound := bindPageContext(ctx, page)
		var done sync.WaitGroup
		done.Add(2)
		go func() { defer done.Done(); cancel() }()
		go func() { defer done.Done(); _ = bound.Close() }()
		done.Wait()
		require.NoError(t, bound.Close())
		require.EqualValues(t, 1, page.closeCalls.Load())
	}
}

// TestContextPageAlreadyCanceledRegistration closes safely even when AfterFunc starts immediately.
func TestContextPageAlreadyCanceledRegistration(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	page := newCancellationPage()
	bound := bindPageContext(ctx, page)
	require.NoError(t, bound.Close())
	require.EqualValues(t, 1, page.closeCalls.Load())
}
