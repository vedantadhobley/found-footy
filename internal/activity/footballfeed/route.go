// Route admission makes old owner inputs drain without changing canonical authority identity.
package footballfeed

import (
	"context"
	"errors"

	"github.com/vedantadhobley/found-footy/internal/domain/football"
)

// currentFeedMatches refuses obsolete routes and inactive ownership before any
// reader claim or canonical reconciliation. A storage error remains retryable.
func currentFeedMatches(ctx context.Context, management FeedManagement, authority football.SourceAuthority, league string) (bool, error) {
	if management == nil {
		return true, nil
	}
	if !football.ValidFeedRoute(authority.Match, league) {
		return false, football.ErrSourceConflict
	}
	target, err := management.CurrentFixtureFeed(ctx, authority)
	if errors.Is(err, football.ErrSourceNotFound) {
		return false, nil
	}
	if err != nil || target == nil {
		return false, err
	}
	return target.Authority == authority && target.League == league, nil
}
