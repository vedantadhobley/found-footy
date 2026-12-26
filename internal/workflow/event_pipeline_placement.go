// Atomic accepted-candidate placement for new EventWorkflow histories.
package workflow

import (
	"fmt"

	"github.com/google/uuid"
	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/workflow"

	videoactivity "github.com/vedantadhobley/found-footy/internal/activity/video"
	visionactivity "github.com/vedantadhobley/found-footy/internal/activity/vision"
	discoverycontract "github.com/vedantadhobley/found-footy/internal/contract/discovery"
	ddiscovery "github.com/vedantadhobley/found-footy/internal/domain/discovery"
	dvideo "github.com/vedantadhobley/found-footy/internal/domain/video"
	dvision "github.com/vedantadhobley/found-footy/internal/domain/vision"
)

// dedupAndCommit applies the same category-scoped matcher and keeper policy as
// the compatibility path, but commits the complete accepted result once.
func (p *pipeline) dedupAndCommit(c clip, vout visionactivity.ValidateClipOutput) {
	matched := p.matchAssets(c)
	if len(matched) == 0 {
		out, ok := p.commitClipPlacement(c, vout, true, uuid.Nil, nil)
		if !ok {
			return
		}
		if p.reversibleSelection {
			p.recordSelectedPlacement(c, true, 0)
			return
		}
		c.assetID = out.WinnerAssetID
		p.assets = append(p.assets, c)
		if c.verified {
			p.verified++
		} else {
			p.unverified++
		}
		p.duplicates += len(c.exactFollowers)
		return
	}

	best := matched[0]
	for _, idx := range matched[1:] {
		if dvideo.IsUpgrade(p.assets[idx].quality(), p.assets[best].quality()) {
			best = idx
		}
	}

	if dvideo.IsUpgrade(c.quality(), p.assets[best].quality()) {
		loserIDs := p.assetIDsAt(matched)
		out, ok := p.commitClipPlacement(c, vout, true, uuid.Nil, loserIDs)
		if !ok {
			return
		}
		if p.reversibleSelection {
			p.recordSelectedPlacement(c, true, len(loserIDs))
			return
		}
		for _, idx := range matched {
			c.popularity += p.assets[idx].popularity
		}
		p.dropAssets(loserIDs)
		c.assetID = out.WinnerAssetID
		p.assets = append(p.assets, c)
		if c.verified {
			p.verified++
		} else {
			p.unverified++
		}
		p.duplicates += len(c.exactFollowers)
		p.superseded += len(loserIDs)
		return
	}

	winnerID := p.assets[best].assetID
	// A losing candidate proves only its own match to the selected winner.
	// Its other matches do not authorize winner-to-incumbent replacement.
	// Retain the former consolidation only for recorded pre-FF-092 histories.
	var loserIndices []int
	if !p.preserveIncumbentsOnLoss {
		for _, idx := range matched {
			if idx != best {
				loserIndices = append(loserIndices, idx)
			}
		}
	}
	var loserIDs []uuid.UUID
	if len(loserIndices) > 0 {
		loserIDs = p.assetIDsAt(loserIndices)
	}
	if _, ok := p.commitClipPlacement(c, vout, false, winnerID, loserIDs); !ok {
		return
	}
	if p.reversibleSelection {
		p.recordSelectedPlacement(c, false, len(loserIDs))
		return
	}
	popularity := 1 + len(c.exactFollowers)
	for _, idx := range loserIndices {
		popularity += p.assets[idx].popularity
	}
	p.assets[best].popularity += popularity
	p.dropAssets(loserIDs)
	p.duplicates += 1 + len(c.exactFollowers)
	p.superseded += len(loserIDs)
}

// commitClipPlacement blocks on the single durable placement activity. A
// successful return means every candidate is terminal and attributed, the
// public clip set/ranking inputs are committed, and staging cleanup completed.
func (p *pipeline) commitClipPlacement(
	c clip,
	vout visionactivity.ValidateClipOutput,
	newWinner bool,
	winnerID uuid.UUID,
	loserIDs []uuid.UUID,
) (videoactivity.CommitClipPlacementOutput, bool) {
	var out videoactivity.CommitClipPlacementOutput
	if p.canceled() {
		return out, false
	}
	candidates, ok := p.placementCandidates(c, newWinner, winnerID)
	if !ok {
		return out, false
	}
	startedAt := workflow.Now(p.ctx)
	var validation *dvision.Evidence
	if p.durableValidation {
		validation = vout.Evidence
	}
	var selection *videoactivity.PlacementSelectionInput
	if p.reversibleSelection {
		selection = &videoactivity.PlacementSelectionInput{
			ID: uuid.NewSHA1(uuid.NameSpaceOID, []byte("selection:"+workflow.GetInfo(p.ctx).WorkflowExecution.RunID+":"+c.tweetURL)),
			Policy: dvideo.SelectionPolicy{MaxHamming: p.maxHamming, MinRun: p.minRun, MaxGaps: p.maxGaps,
				LongMaxHamming: p.longMaxHamming, LongMinRun: p.longMinRun, LongMaxGaps: p.longMaxGaps},
		}
	}
	err := workflow.ExecuteActivity(p.persistCtx,
		(*videoactivity.PersistActivities).CommitClipPlacement,
		videoactivity.CommitClipPlacementInput{
			EventID: p.in.EventID, FixtureID: p.in.FixtureID,
			CaptureVariant: p.variantEvidence,
			NewWinner:      newWinner, WinnerAssetID: winnerID,
			LoserAssetIDs: loserIDs, Candidates: candidates,
			StagingKey: c.stagingKey, MD5: c.md5, MediaFingerprint: c.mediaFingerprint,
			ReuseObservedAssetID: c.reuseObservedAssetID,
			ReusedRendition:      c.reusedRendition,
			HashVersion:          c.hashVersion, FrameHashes: c.frameHashes,
			Width: c.width, Height: c.height, DurationMS: c.durationMS,
			FileSizeBytes: c.fileSizeBytes, Bitrate: c.bitrate,
			FrameRate: p.persistedFrameRate(c),
			Verified:  c.verified, ExtractedMinute: vout.MatchedMinute,
			Validation: validation,
			Selection:  selection,
		}).Get(p.persistCtx, &out)
	if err != nil {
		p.logCandidatePhase(c.tweetURL, "placement", "failed", startedAt)
		if temporal.IsCanceledError(err) {
			return out, false
		}
		p.setTerminalError(fmt.Errorf("commit clip placement for %s: %w", c.tweetURL, err))
		return out, false
	}
	placementState := "passed"
	if out.EventRemoved {
		placementState = "discarded"
	}
	p.logCandidatePhase(c.tweetURL, "placement", placementState, startedAt,
		"asset_id", out.WinnerAssetID.String(), "winner_created", out.WinnerCreated,
		"losers", len(loserIDs), "candidate_count", len(candidates),
		"event_removed", out.EventRemoved)
	for _, candidate := range candidates {
		ownership := p.candidates[candidate.Evidence.TweetURL]
		ownership.state = ddiscovery.CandidateTerminal
		p.candidates[candidate.Evidence.TweetURL] = ownership
		candidateOutcome := string(candidate.Outcome)
		if out.EventRemoved {
			candidateOutcome = string(discoverycontract.OutcomeRejected)
		}
		p.logCandidatePhase(candidate.Evidence.TweetURL, "terminal_persist", "passed", startedAt,
			"candidate_outcome", candidateOutcome)
	}
	if out.EventRemoved {
		if p.reversibleSelection {
			p.assets = nil
			p.exactRoots = make(map[string]uuid.UUID)
			p.mediaObserved = make(map[string]uuid.UUID)
		}
		return out, false
	}
	if p.reversibleSelection {
		if out.Selection == nil {
			p.setTerminalError(fmt.Errorf("selection state missing after placement"))
			return out, false
		}
		if err := p.replaceSelection(out.Selection, out.WinnerAssetID); err != nil {
			p.setTerminalError(err)
			return out, false
		}
		if out.Selection.Skipped != "" {
			p.log.Warn("video reselection skipped", "event_id", p.in.EventID.String(), "reason", string(out.Selection.Skipped))
		}
	} else {
		p.rememberExactRoot(c.md5, out.WinnerAssetID)
		p.rememberExactRoot(c.mediaFingerprint, out.WinnerAssetID)
		if c.mediaFingerprint != "" && c.reuseObservedAssetID == uuid.Nil {
			p.mediaObserved[c.mediaFingerprint] = uuid.NewSHA1(uuid.NameSpaceOID, []byte(p.in.EventID.String()+":"+c.md5))
		}
		p.redirectExactRoots(loserIDs, out.WinnerAssetID)
	}
	if out.Announce {
		p.publishEventUpdate(c.tweetURL, "placement")
	}
	return out, true
}

// persistedFrameRate keeps changed activity payloads behind a Temporal
// version marker. Existing histories retain their original command sequence;
// new histories durably carry the already-probed cadence metadata.
func (p *pipeline) persistedFrameRate(c clip) *float64 {
	if !p.cadenceMetadata {
		return nil
	}
	return c.frameRate
}

// candidateURLs preserves all contributing tweets when two groups merge.
func (c clip) candidateURLs() []string {
	urls := make([]string, 0, 1+len(c.exactFollowers))
	urls = append(urls, c.tweetURL)
	return append(urls, c.exactFollowers...)
}

// placementCandidates records each tweet's own evidence against one winner.
func (p *pipeline) placementCandidates(c clip, newWinner bool, winnerID uuid.UUID) ([]videoactivity.PlacementCandidateInput, bool) {
	urls := c.candidateURLs()
	if c.popularity != len(urls) {
		p.setTerminalError(fmt.Errorf("candidate cluster popularity %d does not match %d owned URLs", c.popularity, len(urls)))
		return nil, false
	}
	if newWinner {
		winnerID = uuid.NewSHA1(uuid.NameSpaceOID, []byte(p.in.EventID.String()+":"+c.md5))
	}
	out := make([]videoactivity.PlacementCandidateInput, 0, len(urls))
	for i, tweetURL := range urls {
		ownership, exists := p.candidates[tweetURL]
		if !exists {
			p.setTerminalError(fmt.Errorf("candidate evidence missing for placement %s", tweetURL))
			return nil, false
		}
		outcome := discoverycontract.OutcomeDuplicate
		detail := jsonDetail(map[string]any{"winner_asset_id": winnerID.String()})
		if newWinner && i == 0 {
			outcome = discoverycontract.OutcomePromoted
			detail = jsonDetail(map[string]any{"asset_id": winnerID.String(), "verified": c.verified})
		}
		out = append(out, videoactivity.PlacementCandidateInput{
			Evidence: ownership.evidence, Outcome: outcome, Detail: detail,
			RawMD5: ownership.rawMD5,
		})
	}
	return out, true
}

func (p *pipeline) dropAssets(ids []uuid.UUID) {
	if len(ids) == 0 {
		return
	}
	drop := make(map[uuid.UUID]struct{}, len(ids))
	for _, id := range ids {
		drop[id] = struct{}{}
	}
	kept := p.assets[:0]
	for _, asset := range p.assets {
		if _, found := drop[asset.assetID]; !found {
			kept = append(kept, asset)
		}
	}
	p.assets = kept
}
