// Source composition tests prove native workers cannot construct the paid client or register cached legacy writers.
package worker

import (
	"context"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	ingestactivity "github.com/vedantadhobley/found-footy/internal/activity/ingest"
	monitoractivity "github.com/vedantadhobley/found-footy/internal/activity/monitor"
	"github.com/vedantadhobley/found-footy/internal/bootstrap"
	"github.com/vedantadhobley/found-footy/internal/config"
)

// footballRegistration records concrete registration without interpreting a workflow history.
type footballRegistration struct {
	workflows  []string
	activities []interface{}
}

// RegisterWorkflow preserves the exact public workflow type names for replay.
func (r *footballRegistration) RegisterWorkflow(fn interface{}) {
	name := runtime.FuncForPC(reflect.ValueOf(fn).Pointer()).Name()
	r.workflows = append(r.workflows, name[strings.LastIndex(name, ".")+1:])
}

// RegisterActivity captures executors that could otherwise mutate after a cached legacy result.
func (r *footballRegistration) RegisterActivity(activities interface{}) {
	r.activities = append(r.activities, activities)
}

// TestFootballNativeRuntimeHasNoPaidClient touches no dependencies at all in ESPN mode.
func TestFootballNativeRuntimeHasNoPaidClient(t *testing.T) {
	deps := &bootstrap.Deps{Cfg: &config.Config{Football: config.FootballConfig{Provider: config.FootballProviderESPN}}}
	paid, err := newLegacyFootballClient(context.Background(), deps)
	require.NoError(t, err)
	require.Nil(t, paid, "not even a nil-client activity wrapper should be needed")
}

// TestFootballSourceWriterRegistrations keeps whole legacy executor structs out of native composition.
func TestFootballSourceWriterRegistrations(t *testing.T) {
	for _, provider := range []config.FootballProvider{config.FootballProviderAPIFootball, config.FootballProviderESPN} {
		t.Run(string(provider), func(t *testing.T) {
			reg := &footballRegistration{}
			cfg := &config.Config{Football: config.FootballConfig{Provider: provider}}
			registerLegacyFootball(reg, cfg, nil, nil, nil)
			if provider == config.FootballProviderESPN {
				require.Empty(t, reg.workflows, "cached source histories must not execute shared effects in native mode")
				require.Empty(t, reg.activities)
			} else {
				require.Equal(t, []string{"IngestWorkflow", "ActivePollWorkflow", "StagingPollWorkflow"}, reg.workflows)
				require.Len(t, reg.activities, 2)
				require.IsType(t, &ingestactivity.Activities{}, reg.activities[0])
				require.IsType(t, &monitoractivity.Activities{}, reg.activities[1])
			}
		})
	}
}
