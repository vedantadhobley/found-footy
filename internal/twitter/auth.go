// Auth flow for the browser service. The account stop precedes every session
// operation. Search verifies inline; explicit maintenance verifies even when
// warm. The static writer may publish only against its loaded snapshot.
package twitter

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"time"
)

// ErrUnauthenticated signals that the service's cookies are stale
// or missing and the browser session is not logged in. Callers
// (search handlers, health checks) use errors.Is against this to
// distinguish "no session, human needs raw-Firefox re-auth" from
// browser/network errors.
var ErrUnauthenticated = errors.New("twitter: session unauthenticated")

// EnsureAuthenticated runs the mtime → warm-path → verify sequence
// and returns nil if the browser session is authenticated.
//
// On authentication failure (verify returned no logged-in indicator),
// returns an error wrapping ErrUnauthenticated and transitions the
// service to StateUnauthenticated. Callers should propagate the
// signal so downstream orchestrators (operator alerts) know
// the fleet is degraded. FF-059 owns the operator recovery implementation.
//
// On infra failure (cookie file corrupt, browser dead), returns a
// wrapping error WITHOUT ErrUnauthenticated — the session state is
// unknown, not proven bad. Failed browser transitions to StateFailed.
func (s *Service) EnsureAuthenticated(ctx context.Context) error {
	return s.ensureAuthenticated(ctx, false)
}

// VerifyAuthenticated always performs a live x.com verification, even when a
// recent successful check would qualify for the warm path. Operator re-auth
// confirmation and scheduled maintenance use this stronger contract.
func (s *Service) VerifyAuthenticated(ctx context.Context) error {
	return s.ensureAuthenticated(ctx, true)
}

func (s *Service) ensureAuthenticated(ctx context.Context, forceVerify bool) error {
	s.authMu.Lock()
	s.setBusy(true)
	defer func() {
		s.setBusy(false)
		s.authMu.Unlock()
	}()
	if s.accountStopped() {
		return errAccountStopped
	}

	// Snapshot the state we need under the read lock. Everything past
	// this point can read these local copies without re-locking; the
	// only writes happen via s.SetState (own lock) or explicit s.mu
	// sections below.
	s.mu.RLock()
	lastLoadedMtime := s.lastLoadedMtime
	lastAuthCheck := s.lastAuthCheck
	state := s.state
	s.mu.RUnlock()

	// Step 1: mtime check. If the shared file has been rewritten since
	// we last loaded, adopt the fresh cookies before deciding anything.
	reloaded, err := s.maybeReloadCookies(ctx, lastLoadedMtime)
	if err != nil {
		// Cookie file is present but broken (bad JSON, no auth_token,
		// browser refused to add cookies). Session state is unknown —
		// guarded callers cannot use the previously healthy session.
		return fmt.Errorf("twitter.EnsureAuthenticated: reload cookies: %w", err)
	}

	// Step 2: warm path. If we didn't just reload and the last verify
	// was recent + successful, trust it — skip the round-trip.
	if s.accountStopped() {
		return errAccountStopped
	}
	if !forceVerify && !reloaded && state == StateHealthy && time.Since(lastAuthCheck) < s.warmPathTTL {
		return nil
	}

	// Step 3: full verify. Navigate x.com/home; look for the logged-in
	// indicator. Bounded by verifyTimeout; caller's ctx cancellation
	// aborts early.
	verifyCtx, cancel := context.WithTimeout(ctx, s.verifyTimeout)
	defer cancel()
	if err := s.browser.VerifySession(verifyCtx, s.verifyTimeout); err != nil {
		reason := "verify failed: " + err.Error()
		if errors.Is(err, ErrUnauthenticated) {
			s.stopAccount("login")
			s.SetState(StateUnauthenticated, reason)
			return fmt.Errorf("twitter.EnsureAuthenticated: %w: %v", ErrUnauthenticated, err)
		}
		s.SetState(StateDegraded, reason)
		return fmt.Errorf("twitter.EnsureAuthenticated: verification inconclusive: %w", err)
	}
	if s.accountStopped() {
		return errAccountStopped
	}
	s.SetState(StateHealthy, "verified")

	// A live session with failed persistence is usable by this process but not
	// a successful maintenance/reauth operation: the next cold fleet instance
	// would still receive stale cookies. Keep StateHealthy (auth is proven) but
	// return the persistence failure to the caller.
	if err := s.BackupCookies(ctx); err != nil {
		return fmt.Errorf("twitter.EnsureAuthenticated: persist verified cookies: %w", err)
	}
	return nil
}

// maybeReloadCookies compares the full session for guarded services. A bad
// snapshot must not authorize navigation with an old profile. Unguarded
// compatibility callers retain the original mtime-based reload behavior.
func (s *Service) maybeReloadCookies(ctx context.Context, lastLoadedMtime time.Time) (bool, error) {
	mtime, err := BackupFileMtime(s.cookieFile)
	if err != nil {
		// Missing file is normal on first boot before raw login has captured
		// a session. Not an error — just nothing to reload.
		if os.IsNotExist(err) && s.accountPermit == "" {
			return false, nil
		}
		err = fmt.Errorf("stat %s: %w", s.cookieFile, err)
		s.recordCookieReload(ctx, err)
		return false, err
	}
	// In the guarded service the file is authoritative, even when an operator
	// replacement has the same or an older mtime. Never use a stale profile.
	if s.accountPermit == "" && !mtime.After(lastLoadedMtime) {
		return false, nil
	}

	// Never transition to loading until a valid snapshot has been read.
	cookies, _, err := ReadBackup(s.cookieFile)
	if err != nil {
		if s.accountPermit != "" {
			s.recordCookieReload(ctx, err)
			return false, err
		}
		s.mu.Lock()
		s.lastLoadedMtime = mtime
		s.mu.Unlock()
		s.recordCookieReload(ctx, err)
		return false, nil
	}

	fp := Fingerprint(cookies)
	s.mu.RLock()
	same := fp == s.lastFingerprint
	s.mu.RUnlock()
	if same && s.accountPermit != "" {
		s.recordCookieReload(ctx, nil)
		return false, nil
	}
	s.SetState(StateLoading, "reloading cookies from shared backup file")

	if err := s.browser.ReplaceCookies(cookies); err != nil {
		// Browser is in a weird state. Escalate to failed — process
		// restart is cleaner than trying to recover an unknown context.
		s.SetState(StateFailed, "replace cookies failed: "+err.Error())
		err = fmt.Errorf("replace cookies: %w", err)
		s.recordCookieReload(ctx, err)
		return false, err
	}

	s.mu.Lock()
	s.lastLoadedMtime = mtime
	s.lastFingerprint = fp
	s.mu.Unlock()
	s.recordCookieReload(ctx, nil)
	return true, nil
}

// BackupCookies conditionally publishes a static browser refresh. Event
// instances never export cookies. A concurrent login wins over this writer.
func (s *Service) BackupCookies(ctx context.Context) (err error) {
	if s.sessionReadOnly {
		return nil
	}
	if s.accountStopped() {
		return errAccountStopped
	}
	defer func() { s.recordCookieBackup(ctx, err) }()
	cookies, err := s.browser.GetCookies()
	if err != nil {
		return fmt.Errorf("twitter.BackupCookies: %w", err)
	}
	// Filter to Twitter-domain cookies for the fingerprint — same set
	// we'd persist. Prevents unrelated cookies (from a stray redirect)
	// from constantly flipping the fingerprint and forcing writes.
	filtered := filterToTwitterDomain(cookies)
	if len(filtered) == 0 {
		// Nothing to persist yet; not an error. See docstring.
		return nil
	}
	fp := Fingerprint(filtered)

	s.mu.RLock()
	expected := s.lastFingerprint
	s.mu.RUnlock()
	if fp == expected {
		return nil
	}

	if err := WriteBackupIfCurrent(s.cookieFile, cookies, time.Now().UTC(), expected); err != nil {
		return fmt.Errorf("twitter.BackupCookies: %w", err)
	}

	// Mtime is diagnostic only for the guarded service. The next request
	// compares contents in case another writer has already won a later race.
	mtime, statErr := BackupFileMtime(s.cookieFile)
	s.mu.Lock()
	s.lastFingerprint = fp
	if statErr == nil {
		s.lastLoadedMtime = mtime
	}
	s.mu.Unlock()
	return nil
}

// setBusy adjusts the active-operation count. Auth and search may overlap, so
// a counter keeps /status.busy true until the last operation finishes. It uses
// s.mu rather than authMu so status reads do not wait on authentication.
func (s *Service) setBusy(v bool) {
	s.mu.Lock()
	if v {
		s.busyCount++
	} else if s.busyCount > 0 {
		s.busyCount--
	}
	s.mu.Unlock()
}

func (s *Service) recordCookieBackup(_ context.Context, err error) {
	now := time.Now().UTC()
	s.mu.Lock()
	previousError := s.lastCookieBackupError
	s.lastCookieBackupAttempt = now
	if err == nil {
		s.lastCookieBackupSuccess = now
		s.lastCookieBackupError = ""
	} else {
		s.lastCookieBackupError = err.Error()
	}
	s.mu.Unlock()

	if s.auditEmit == nil {
		return
	}
	if err != nil && previousError != err.Error() {
		s.auditEmit("twitter.cookie_backup_failed", map[string]any{"error": err.Error()})
	} else if err == nil && previousError != "" {
		s.auditEmit("twitter.cookie_backup_recovered", nil)
	}
}

func (s *Service) recordCookieReload(_ context.Context, err error) {
	if err != nil && s.accountPermit != "" {
		s.SetState(StateDegraded, "session snapshot unavailable")
	}
	now := time.Now().UTC()
	s.mu.Lock()
	previousError := s.lastCookieReloadError
	s.lastCookieReloadAttempt = now
	if err == nil {
		s.lastCookieReloadSuccess = now
		s.lastCookieReloadError = ""
	} else {
		s.lastCookieReloadError = err.Error()
	}
	s.mu.Unlock()

	if s.auditEmit == nil {
		return
	}
	if err != nil && previousError != err.Error() {
		s.auditEmit("twitter.cookie_reload_failed", map[string]any{"error": err.Error()})
	} else if err == nil && previousError != "" {
		s.auditEmit("twitter.cookie_reload_recovered", nil)
	}
}

// handleAuthenticate is the operator-facing endpoint that reports
// the current auth state + instructions to re-auth.
//
// If healthy → 200 { state: "healthy" }.
//
// If unauthenticated → 503 { state, action_required, reauth_url,
// reauth_command, message }. The configured URL and command open the raw-
// Firefox recovery container; its own /status proves capture separately.
//
// If starting/loading/failed → 503 with the state but no reauth
// instructions — either not our problem yet (transient) or a
// process restart is the fix (failed).
func (s *Service) handleAuthenticate(w http.ResponseWriter, r *http.Request) {
	state, reason := s.State()
	w.Header().Set("Content-Type", "application/json")
	if s.accountStopped() {
		writeAccountStop(w)
		return
	}

	if state == StateHealthy {
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"state": string(state),
		})
		return
	}

	resp := map[string]any{
		"state":  string(state),
		"reason": reason,
	}
	if state == StateUnauthenticated {
		vncURL := s.reauthURL
		startCmd := s.reauthCommand
		resp["action_required"] = "manual_reauth"
		if vncURL != "" {
			resp["reauth_url"] = vncURL
		}
		if startCmd != "" {
			resp["reauth_command"] = startCmd
		}
		resp["message"] = buildReauthMessage(vncURL, startCmd)
	}
	w.WriteHeader(http.StatusServiceUnavailable)
	_ = json.NewEncoder(w).Encode(resp)
}

// buildReauthMessage assembles the human-readable re-auth instruction
// from whatever URL + command are configured. Handles partial config
// (only URL set, only command set, neither set) cleanly.
func buildReauthMessage(vncURL, startCmd string) string {
	switch {
	case vncURL != "" && startCmd != "":
		return fmt.Sprintf("Twitter session expired. Start the VNC container: `%s`. Then log in at %s.", startCmd, vncURL)
	case vncURL != "":
		return fmt.Sprintf("Twitter session expired. Log in via VNC at %s (start the container first if it's not running).", vncURL)
	case startCmd != "":
		return fmt.Sprintf("Twitter session expired. Start the VNC container (`%s`) and log in.", startCmd)
	default:
		return "Twitter session expired. Start the VNC container and log in manually — see docs/design/proposals/twitter-port.md."
	}
}

// handleAuthVerify forces a full authentication cycle. Maintenance uses this
// to bypass the warm path; raw-Firefox recovery uses it after publishing a new
// snapshot. POST-only — GET responses would let
// dashboard health probes accidentally trigger real x.com traffic.
//
// Response mirrors handleAuthenticate: 200 { state: "healthy" } on
// success, 503 with reason on failure.
func (s *Service) handleAuthVerify(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST")
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	err := s.VerifyAuthenticated(r.Context())
	state, reason := s.State()
	w.Header().Set("Content-Type", "application/json")
	if errors.Is(err, errAccountStopped) || s.accountStopped() {
		writeAccountStop(w)
		return
	}

	if err == nil && state == StateHealthy {
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"state": string(state),
		})
		return
	}
	w.WriteHeader(http.StatusServiceUnavailable)
	resp := map[string]any{
		"state":  string(state),
		"reason": reason,
	}
	if err != nil {
		resp["error"] = err.Error()
	}
	_ = json.NewEncoder(w).Encode(resp)
}
