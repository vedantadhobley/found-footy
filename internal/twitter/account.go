// Account admission is a shared stop, not a quota estimate or a retry timer.
package twitter

import (
	"errors"
	"io"
	"net/http"
	"os"
	"syscall"

	twittercontract "github.com/vedantadhobley/found-footy/internal/contract/twittersearch"
)

var errAccountStopped = errors.New("twitter: browser account stopped; operator review required")

// writeAccountStop is a local refusal, not a fabricated upstream status.
func writeAccountStop(w http.ResponseWriter) {
	writeSearchClassifiedError(w, http.StatusLocked, "account_stopped", errAccountStopped.Error(),
		twittercontract.ResultUpstreamError, twittercontract.SearchEvidence{AccountStopped: true})
}

// openPermit requires a pre-existing, revocable local file. No process creates
// a permit. Empty, unfamiliar, inaccessible and read-only state all deny work.
func openPermit(path string) (*os.File, error) {
	f, err := os.OpenFile(path, os.O_RDWR|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	const permit = "enabled\n"
	info, statErr := f.Stat()
	if statErr == nil && info.Mode().IsRegular() && info.Size() == int64(len(permit)) {
		var value [len(permit)]byte
		if _, err = io.ReadFull(f, value[:]); err == nil && string(value[:]) == permit {
			return f, nil
		}
	}
	_ = f.Close()
	if statErr != nil || err != nil {
		return nil, errors.Join(statErr, err)
	}
	return nil, errAccountStopped
}

// accountStopped always consults the shared inode, including before scrolling.
// The production binary fixes the path; isolated synthetic services omit it.
func (s *Service) accountStopped() bool {
	if s.accountPermit == "" {
		return false
	}
	if s.stopFailed.Load() {
		return true
	}
	f, err := openPermit(s.accountPermit)
	if err != nil {
		return true
	}
	_ = f.Close()
	return false
}

// stopAccount revokes the shared permit before returning a provider refusal.
// Truncation cannot accidentally grant access, even on a partial write.
func (s *Service) stopAccount(reason string) {
	if s.accountPermit == "" {
		return
	}
	f, err := openPermit(s.accountPermit)
	if errors.Is(err, errAccountStopped) {
		// A stopped permit already prevents access. Never repair it here.
		return
	}
	if err == nil {
		err = f.Truncate(0)
		if err == nil {
			err = f.Sync()
		}
		_ = f.Close()
	}
	if err != nil {
		s.stopFailed.Store(true)
	}
	if s.auditEmit != nil {
		s.auditEmit("twitter.account_stopped", map[string]any{"reason": reason, "persisted": err == nil})
	}
}
