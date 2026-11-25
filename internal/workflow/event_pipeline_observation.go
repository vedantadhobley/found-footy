// Shared observation waits retain candidate ownership while releasing capped vision execution slots.
package workflow

import (
	"fmt"
	"sort"
	"time"

	"github.com/google/uuid"
	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/workflow"

	discoveryactivity "github.com/vedantadhobley/found-footy/internal/activity/discovery"
	visionactivity "github.com/vedantadhobley/found-footy/internal/activity/vision"
	ddiscovery "github.com/vedantadhobley/found-footy/internal/domain/discovery"
	dvideo "github.com/vedantadhobley/found-footy/internal/domain/video"
	dvision "github.com/vedantadhobley/found-footy/internal/domain/vision"
)

// observationClip preserves the exact staged bytes and preprocessing across failed-run replacement.
func (c clip) observationClip() dvision.ObservationClip {
	return dvision.ObservationClip{
		MD5: c.md5, MediaFingerprint: c.mediaFingerprint, StagingKey: c.stagingKey,
		HashVersion: string(c.hashVersion), FrameHashes: c.frameHashes,
		Width: c.width, Height: c.height, DurationMS: c.durationMS,
		SizeBytes: c.fileSizeBytes, Bitrate: c.bitrate, FrameRate: c.frameRate,
	}
}

// fireObservation schedules only model ownership on the capped queue; join reads use the general queue.
func (p *pipeline) fireObservation(c clip, validation visionactivity.ValidateClipInput, read bool) {
	if p.canceled() {
		return
	}
	owned, ok := p.candidates[c.tweetURL]
	if !ok || p.observationPolicy == nil {
		p.setTerminalError(fmt.Errorf("observation candidate ownership or policy missing"))
		return
	}
	validation.CaptureEvidence, validation.MD5 = true, c.md5
	if c.observationBinding != nil {
		validation.APIElapsed = c.observationBinding.Expected.Elapsed
		validation.APIExtra = c.observationBinding.Expected.Extra
	}
	input := visionactivity.ObserveClipInput{
		Validate: validation, Evidence: owned.evidence,
		WorkflowID: workflow.GetInfo(p.ctx).WorkflowExecution.ID,
		Binding:    c.observationBinding, Policy: *p.observationPolicy, Clip: c.observationClip(),
	}
	var future workflow.Future
	if read {
		readCtx := workflow.WithActivityOptions(p.ctx, workflow.ActivityOptions{
			StartToCloseTimeout: discoveryPGShortActivityTTL,
			RetryPolicy: &temporal.RetryPolicy{InitialInterval: time.Second,
				BackoffCoefficient: 2, MaximumAttempts: discoveryPGRetryAttempts},
		})
		future = workflow.ExecuteActivity(readCtx, (*visionactivity.Activities).ReadClipObservation, input)
	} else {
		future = workflow.ExecuteActivity(p.visionCtx, (*visionactivity.Activities).ObserveClip, input)
	}
	p.inFlight++
	p.selector.AddFuture(future, p.onObservationDone(c, validation))
}

// onObservationDone keeps pending/follower state intact until an actual event evaluation arrives.
func (p *pipeline) onObservationDone(c clip, input visionactivity.ValidateClipInput) func(workflow.Future) {
	return func(future workflow.Future) {
		p.inFlight--
		if p.canceled() {
			return
		}
		var out visionactivity.ObserveClipOutput
		if err := future.Get(p.ctx, &out); err != nil {
			p.finishObservation(c, nil, err)
			return
		}
		if out.Validation != nil {
			p.finishObservation(c, out.Validation, nil)
			return
		}
		if out.Binding == nil || out.NotBefore.IsZero() {
			p.finishObservation(c, nil, fmt.Errorf("observation wait lacks binding or deadline"))
			return
		}
		if err := out.Binding.ValidatePrepared(); err != nil {
			p.finishObservation(c, nil, fmt.Errorf("invalid observation wait binding: %w", err))
			return
		}
		if out.Binding.EventID != p.in.EventID || out.Binding.FixtureID != p.in.FixtureID || out.Binding.TweetURL != c.tweetURL {
			p.finishObservation(c, nil, fmt.Errorf("observation wait candidate mismatch"))
			return
		}
		if !out.Binding.Policy.Equal(*p.observationPolicy) || out.Binding.Clip.MD5 != c.md5 || out.Binding.Clip.StagingKey != c.stagingKey {
			p.finishObservation(c, nil, fmt.Errorf("observation wait changed pinned processing inputs"))
			return
		}
		if c.observationBinding != nil && c.observationBinding.ObservationID != uuid.Nil &&
			(out.Binding.ObservationID != c.observationBinding.ObservationID || out.Binding.Key != c.observationBinding.Key) {
			p.finishObservation(c, nil, fmt.Errorf("observation wait changed the bound generation"))
			return
		}
		if out.Binding.ObservationID == uuid.Nil && !out.Retry {
			p.finishObservation(c, nil, fmt.Errorf("unbound observation wait cannot read a generation"))
			return
		}
		c.observationBinding = out.Binding
		owned := p.candidates[c.tweetURL]
		owned.observationBinding = out.Binding
		p.candidates[c.tweetURL] = owned
		wait := out.NotBefore.Sub(workflow.Now(p.ctx))
		if wait <= 0 {
			// A completed read must never cause an immediate hot polling loop.
			wait = p.observationPolicy.PollInterval
		}
		timer := workflow.NewTimer(p.ctx, wait)
		p.inFlight++
		p.selector.AddFuture(timer, func(f workflow.Future) {
			p.inFlight--
			if p.canceled() {
				return
			}
			if err := f.Get(p.ctx, nil); err != nil {
				p.finishObservation(c, nil, err)
				return
			}
			p.fireObservation(c, input, !out.Retry)
		})
	}
}

// finishObservation reuses the existing terminal evaluation/placement path without a new command.
func (p *pipeline) finishObservation(c clip, out *visionactivity.ValidateClipOutput, err error) {
	future, result := workflow.NewFuture(p.ctx)
	if err != nil {
		result.SetError(err)
	} else {
		result.SetValue(*out)
	}
	p.inFlight++
	p.onVisionDone(c)(future)
}

// restoreObservationCandidate resumes the exact durable processing binding before any new candidate work.
func (p *pipeline) restoreObservationCandidate(candidate discoveryactivity.RecoveryCandidate) error {
	binding := candidate.ObservationBinding
	if binding == nil {
		return fmt.Errorf("missing observation recovery binding")
	}
	if err := binding.Validate(); err != nil {
		return fmt.Errorf("invalid observation recovery binding: %w", err)
	}
	if binding.EventID != p.in.EventID || binding.FixtureID != p.in.FixtureID || binding.TweetURL != candidate.Evidence.TweetURL {
		return fmt.Errorf("observation recovery candidate mismatch")
	}
	if p.observationPolicy == nil || !binding.Policy.Equal(*p.observationPolicy) {
		return fmt.Errorf("observation recovery policy mismatch")
	}
	media := binding.Clip
	c := clip{
		tweetURL: binding.TweetURL, md5: media.MD5, mediaFingerprint: media.MediaFingerprint,
		stagingKey: media.StagingKey, hashVersion: dvideo.FrameHashVersion(media.HashVersion), frameHashes: media.FrameHashes,
		width: media.Width, height: media.Height, durationMS: media.DurationMS,
		fileSizeBytes: media.SizeBytes, bitrate: media.Bitrate, frameRate: media.FrameRate,
		popularity: 1, observationBinding: binding,
	}
	p.candidates[c.tweetURL] = candidateOwnership{
		evidence: candidate.Evidence, state: ddiscovery.CandidateInFlight, rawMD5: media.MD5, observationBinding: binding,
	}
	p.timings[c.tweetURL] = candidateTiming{observedAt: workflow.Now(p.ctx), searchAttempt: candidate.Evidence.SearchAttempt, recovered: true}
	p.spawned++
	p.passed++ // A durable binding exists only after the candidate's hash gate passed.
	p.pending = append(p.pending, c)
	c.visionStartedAt = workflow.Now(p.ctx)
	p.fireObservation(c, visionactivity.ValidateClipInput{
		EventID: p.in.EventID, FixtureID: p.in.FixtureID, StagingKey: c.stagingKey,
		APIElapsed: binding.Expected.Elapsed, APIExtra: binding.Expected.Extra,
	}, true)
	return nil
}

// cancelObservationCandidates terminalizes this workflow's references without canceling shared owners.
func (p *pipeline) cancelObservationCandidates() error {
	ctx, _ := workflow.NewDisconnectedContext(p.ctx)
	ctx = workflow.WithActivityOptions(ctx, workflow.ActivityOptions{
		StartToCloseTimeout: discoveryPGShortActivityTTL,
		RetryPolicy: &temporal.RetryPolicy{InitialInterval: time.Second,
			BackoffCoefficient: 2, MaximumAttempts: discoveryPGRetryAttempts},
	})
	urls := make([]string, 0, len(p.candidates))
	for url, candidate := range p.candidates {
		if candidate.state != ddiscovery.CandidateTerminal {
			urls = append(urls, url)
		}
	}
	sort.Strings(urls)
	for _, url := range urls {
		candidate := p.candidates[url]
		if err := workflow.ExecuteActivity(ctx, (*discoveryactivity.Activities).UpsertCandidateOutcome,
			discoveryactivity.UpsertCandidateOutcomeInput{Evidence: candidate.evidence,
				Outcome: discoveryactivity.OutcomeFailed, RejectReason: "canceled", OnlyIfPending: true},
		).Get(ctx, nil); err != nil {
			return fmt.Errorf("persist canceled observation candidate: %w", err)
		}
		candidate.state, candidate.observationBinding = ddiscovery.CandidateTerminal, nil
		p.candidates[url] = candidate
	}
	return nil
}
