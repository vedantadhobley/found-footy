// event_pipeline.go — the EventWorkflow consumer engine (#164c-b): the
// serialized Selector queue that drains download, dense-hash, and vision
// activities, running exact-media ownership → hash → vision → category-scoped
// perceptual dedup → atomic placement per unique clip. The legacy VideoWorkflow
// child remains replayable.
//
// All state (assets / pending / hashing / inFlight) lives in the `pipeline`
// struct and
// is mutated only inside the Selector callbacks + the producer's
// spawnCandidate —
// which, because Temporal coroutines are cooperatively scheduled (one runs at
// a time, yielding only at Get/Sleep/Select/Await), are automatically
// race-free. That single-threadedness IS the serialization; no locks.
//
// The lone step that MUST be serial is dedup (match against assets∪pending):
// two clips deciding "am I a dup?" simultaneously would both slip through.
// Everything else runs in parallel across distinct content. Exact-byte
// arrivals share one dense hash claim. See the FF-022 decision record.
package workflow

import (
	"time"

	"github.com/google/uuid"
	"go.temporal.io/sdk/log"
	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/workflow"

	videoactivity "github.com/vedantadhobley/found-footy/internal/activity/video"
	discoverycontract "github.com/vedantadhobley/found-footy/internal/contract/discovery"
	ddiscovery "github.com/vedantadhobley/found-footy/internal/domain/discovery"
	dvideo "github.com/vedantadhobley/found-footy/internal/domain/video"
	dvision "github.com/vedantadhobley/found-footy/internal/domain/vision"
)

// clip is a candidate's fingerprint + metadata held in workflow memory for
// the event's lifetime. assets holds kept unique clips; pending holds
// deduped-new clips whose vision is still in flight (closes the dedup race).
type clip struct {
	tweetURL             string
	md5                  string
	mediaFingerprint     string    // exact encoded media; event scope is supplied by this workflow
	reuseObservedAssetID uuid.UUID // retained representative for a metadata-only follower
	reusedRendition      bool      // duplicate-only placement has no staging object
	hashVersion          dvideo.FrameHashVersion
	frameHashes          []uint64
	stagingKey           string
	width, height        int
	durationMS           int
	fileSizeBytes        int64
	bitrate              *int
	frameRate            *float64
	popularity           int       // accumulated sightings: own (1) + exact-media followers while pending
	exactFollowers       []string  // exact-media candidate URLs awaiting the representative's terminal result
	verified             bool      // vision verdict; set at promote — the dedup category (verified↔verified only)
	assetID              uuid.UUID // set once promoted
	visionStartedAt      time.Time // workflow-observed start of the vision activity
	observationBinding   *dvision.ObservationBinding
}

// exactKey keeps legacy histories on raw MD5 while new candidates with
// complete media evidence share a claim despite harmless MP4 tag differences.
func (c clip) exactKey() string {
	if c.mediaFingerprint != "" {
		return c.mediaFingerprint
	}
	return c.md5
}

// hashClaim serializes dense hashing for one exact-media identity. The primary
// owns the active HashVideo call; waiting candidates are media-identical fallbacks. A
// failed primary hands ownership to the next candidate instead of losing the
// cluster or reusing a potentially bad staging object.
type hashClaim struct {
	primary   clip
	waiting   []clip
	startedAt time.Time
}

// pipeline holds the consumer's state + the pre-built activity contexts.
type pipeline struct {
	ctx       workflow.Context
	log       log.Logger
	in        EventWorkflowInput
	selector  workflow.Selector
	startedAt time.Time

	// Dedup policy (from the start-of-workflow config read → deterministic).
	// Zero longMinRun disables the sustained route for pre-policy histories.
	maxHamming, minRun, maxGaps             int
	longMaxHamming, longMinRun, longMaxGaps int
	terminalVideoFailures                   bool
	preHashMD5Claim                         bool
	durableCandidates                       bool
	durableDownloadFailures                 bool
	durableVisionFailures                   bool
	deferExactFollowerOutcomes              bool
	atomicPlacement                         bool
	canonicalExactAliases                   bool
	cadenceMetadata                         bool
	variantEvidence                         bool
	preserveIncumbentsOnLoss                bool
	durableValidation                       bool
	reversibleSelection                     bool
	eventUpdateContract                     bool
	mediaIdentity                           bool
	observationPolicy                       *dvision.ObservationPolicy

	// activity option ctxs
	downloadCtx workflow.Context
	hashCtx     workflow.Context
	visionCtx   workflow.Context
	persistCtx  workflow.Context

	// state — mutated only in callbacks / spawnCandidate (single-threaded)
	downloads     map[videoactivity.TwitterRendition][]string       // in-flight only; followers in discovery order
	browserFiles  map[discoverycontract.BrowserFileKey]*browserFile // run-local, never a cross-event verdict
	assets        []clip
	exactRoots    map[string]uuid.UUID
	mediaObserved map[string]uuid.UUID // fingerprint -> retained representative, including retired variants
	pending       []clip
	hashing       map[string]*hashClaim
	inFlight      int
	searchDone    bool
	searchErr     error
	terminalErr   error
	childSeq      int
	candidates    map[string]candidateOwnership
	timings       map[string]candidateTiming

	// outcome counters (for the workflow output / logs)
	spawned, passed, rejectedClips, duplicates, verified, unverified, superseded, failed int
}

func newPipeline(ctx workflow.Context, in EventWorkflowInput, cfg pipelineConfig, log log.Logger) *pipeline {
	return &pipeline{
		ctx:        ctx,
		log:        log,
		in:         in,
		selector:   workflow.NewSelector(ctx),
		startedAt:  cfg.startedAt,
		maxHamming: cfg.maxHamming, minRun: cfg.minRun, maxGaps: cfg.maxGaps,
		longMaxHamming: cfg.longMaxHamming, longMinRun: cfg.longMinRun, longMaxGaps: cfg.longMaxGaps,
		terminalVideoFailures:      cfg.terminalVideoFailures,
		preHashMD5Claim:            cfg.preHashMD5Claim,
		durableCandidates:          cfg.durableCandidates,
		durableDownloadFailures:    cfg.durableDownloadFailures,
		durableVisionFailures:      cfg.durableVisionFailures,
		deferExactFollowerOutcomes: cfg.deferExactFollowerOutcomes,
		atomicPlacement:            cfg.atomicPlacement,
		canonicalExactAliases:      cfg.canonicalExactAliases,
		cadenceMetadata:            cfg.cadenceMetadata,
		variantEvidence:            cfg.variantEvidence,
		preserveIncumbentsOnLoss:   cfg.preserveIncumbentsOnLoss,
		durableValidation:          cfg.durableValidation,
		reversibleSelection:        cfg.reversibleSelection,
		eventUpdateContract:        cfg.eventUpdateContract,
		mediaIdentity:              cfg.mediaIdentity,
		observationPolicy:          cfg.observationPolicy,
		downloadCtx:                videoDownloadActivityContext(ctx),
		hashCtx:                    videoHashActivityContext(ctx),
		visionCtx:                  visionActivityContext(ctx, cfg.isolatedVision),
		persistCtx: workflow.WithActivityOptions(ctx, workflow.ActivityOptions{
			StartToCloseTimeout: 2 * time.Minute, // S3 copy + pg writes
			RetryPolicy:         &temporal.RetryPolicy{InitialInterval: time.Second, BackoffCoefficient: 2, MaximumAttempts: 5},
		}),
		hashing:       make(map[string]*hashClaim),
		exactRoots:    make(map[string]uuid.UUID),
		mediaObserved: make(map[string]uuid.UUID),
		candidates:    make(map[string]candidateOwnership),
		timings:       make(map[string]candidateTiming),
	}
}

type pipelineConfig struct {
	isolatedVision                          bool
	maxHamming, minRun, maxGaps             int
	longMaxHamming, longMinRun, longMaxGaps int
	terminalVideoFailures                   bool
	preHashMD5Claim                         bool
	durableCandidates                       bool
	durableDownloadFailures                 bool
	durableVisionFailures                   bool
	deferExactFollowerOutcomes              bool
	atomicPlacement                         bool
	canonicalExactAliases                   bool
	cadenceMetadata                         bool
	variantEvidence                         bool
	preserveIncumbentsOnLoss                bool
	durableValidation                       bool
	reversibleSelection                     bool
	eventUpdateContract                     bool
	mediaIdentity                           bool
	observationPolicy                       *dvision.ObservationPolicy
	startedAt                               time.Time
}

// candidateOwnership joins immutable evidence to the workflow-local lifecycle
// state. Only a successful terminal UPSERT may advance a durable candidate to
// CandidateTerminal.
type candidateOwnership struct {
	evidence           discoverycontract.CandidateEvidence
	state              ddiscovery.CandidateState
	rawMD5             string // source-byte evidence, independent of its selected media asset
	observationBinding *dvision.ObservationBinding
}

// candidateTiming is workflow-local measurement state. It is never persisted
// and never participates in a command or acceptance decision.
type candidateTiming struct {
	observedAt    time.Time
	searchAttempt int
	recovered     bool
}

// restoreAssets seeds the serialized consumer with durable live assets from a
// prior failed EventWorkflow execution. Without this, a replacement run would
// forget its exact/perceptual dedup set and could treat an already-surfaced
// clip as new. The activity projection uses current public evidence order,
// preserving deterministic winner preference across recovery.
func (p *pipeline) restoreAssets(
	restored []videoactivity.RestoredEventAsset,
	aliases []videoactivity.RestoredExactAlias,
) {
	for _, asset := range restored {
		popularity := asset.Popularity
		if popularity < 1 {
			popularity = 1
		}
		p.assets = append(p.assets, clip{
			md5: asset.MD5, mediaFingerprint: asset.MediaFingerprint,
			hashVersion: dvideo.NormalizeFrameHashVersion(asset.HashVersion),
			frameHashes: asset.FrameHashes,
			width:       asset.Width, height: asset.Height, durationMS: asset.DurationMS,
			fileSizeBytes: asset.FileSizeBytes, bitrate: asset.Bitrate, frameRate: asset.FrameRate,
			popularity: popularity, verified: asset.Verified, assetID: asset.AssetID,
		})
		p.rememberExactRoot(asset.MD5, asset.AssetID)
		p.rememberExactRoot(asset.MediaFingerprint, asset.AssetID)
		if asset.MediaFingerprint != "" {
			p.mediaObserved[asset.MediaFingerprint] = asset.AssetID
		}
	}
	for _, alias := range aliases {
		p.rememberExactRoot(alias.MD5, alias.AssetID)
		p.rememberExactRoot(alias.MediaFingerprint, alias.AssetID)
		if alias.MediaFingerprint != "" && alias.ObservedAssetID != uuid.Nil {
			p.mediaObserved[alias.MediaFingerprint] = alias.ObservedAssetID
		}
	}
}

// rememberExactRoot records the current live representative for one known MD5
// variant. The map is version-gated because it changes the command sequence:
// a recurring retired variant now skips hash/vision and credits its live root.
func (p *pipeline) rememberExactRoot(md5 string, rootID uuid.UUID) {
	if !p.canonicalExactAliases || md5 == "" || rootID == uuid.Nil {
		return
	}
	p.exactRoots[md5] = rootID
}

// redirectExactRoots preserves identity when a winner supersedes assets. Every
// exact variant formerly represented by a loser must now resolve to the new
// live root; otherwise a recurrence can try to recreate a retired asset UUID.
func (p *pipeline) redirectExactRoots(loserIDs []uuid.UUID, winnerID uuid.UUID) {
	if !p.canonicalExactAliases || winnerID == uuid.Nil || len(loserIDs) == 0 {
		return
	}
	losers := make(map[uuid.UUID]struct{}, len(loserIDs))
	for _, id := range loserIDs {
		losers[id] = struct{}{}
	}
	for md5, rootID := range p.exactRoots {
		if _, found := losers[rootID]; found {
			p.exactRoots[md5] = winnerID
		}
	}
}
