// Guard expensive browser creation against concurrent withdrawal and cancellation.
package fleet

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/vedantadhobley/found-footy/internal/contract/discovery"
)

type ownedFleet interface {
	ProvisionOwned(context.Context, discovery.BrowserOwner) (string, error)
	ReleaseOwned(context.Context, discovery.BrowserOwner, string) error
}

// provisionOwned checks both sides of the non-transactional Docker call. A
// canceled warm-up may already belong to the confirmed search, so cancellation
// alone never proves ownership ended. Lost Docker replies fall to the reaper.
func provisionOwned(ctx context.Context, fleet ownedFleet, owner discovery.BrowserOwner,
	demand func(context.Context, discovery.BrowserOwner) (bool, error),
) (ProvisionFirefoxOutput, error) {
	var empty ProvisionFirefoxOutput
	live, err := demand(ctx, owner)
	if err != nil || !live {
		return empty, err
	}
	if err := ctx.Err(); err != nil {
		return empty, err
	}
	id, createErr := fleet.ProvisionOwned(ctx, owner)
	if id == "" {
		if createErr == nil {
			createErr = fmt.Errorf("fleet.ProvisionFirefox: missing container ID")
		}
		return empty, createErr
	}
	check, cancel := context.WithTimeout(context.WithoutCancel(ctx), 12*time.Second)
	defer cancel()
	live, err = demand(check, owner)
	if err != nil {
		return empty, errors.Join(createErr, err)
	}
	if !live {
		return empty, errors.Join(createErr, fleet.ReleaseOwned(check, owner, id))
	}
	if createErr != nil || ctx.Err() != nil {
		return empty, errors.Join(createErr, ctx.Err())
	}
	return ProvisionFirefoxOutput{ContainerID: id}, nil
}
