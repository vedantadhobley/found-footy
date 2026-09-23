// main.go — read-only FF-081 video-quality graph and keeper-policy audit.
//
// The command consumes query.sql's CSV on stdin. It has no database client or
// credentials and cannot mutate production. Example from the repository root:
//
//	docker exec -i found-footy-prod-postgres psql -qAt -v ON_ERROR_STOP=1 \
//	  -U ffuser -d found_footy < scripts/audit_video_quality/query.sql | \
//	docker run --rm -i -v "$PWD:/src" -w /src golang:1.25.11-bookworm \
//	  go run ./scripts/audit_video_quality
package main

import (
	"flag"
	"fmt"
	"os"
)

// main validates flags, reads the corpus, and emits a bounded report.
func main() {
	if err := run(); err != nil {
		fmt.Fprintf(os.Stderr, "audit_video_quality: %v\n", err)
		os.Exit(1)
	}
}

// run owns the command's testable stdin-to-report boundary.
func run() error {
	maxPermutations := flag.Int("max-permutations", 100_000,
		"maximum exhaustive or deterministic sampled arrival orders per component")
	detailLimit := flag.Int("details", 30, "maximum prioritized components to print; -1 prints all")
	reviewCSV := flag.Bool("review-csv", false,
		"emit a stable direct-pair human-review manifest instead of the diagnostic report")
	overlapJSON := flag.Bool("overlap-json", false,
		"emit offline aligned-section NDJSON beside existing quality baselines; no keeper changes")
	pairCorpus := flag.Bool("pair-corpus", false,
		"read a reviewed-pair JSON corpus from stdin; requires -overlap-json")
	restorationJSON := flag.Bool("restoration-json", false,
		"compare FF-092 placement with offline direct-match restoration; no production changes")
	popularityJSON := flag.Bool("popularity-json", false,
		"audit exact support and alternate source ownership on recorded selected roots; no policy changes")
	directSupportJSON := flag.Bool("direct-support-json", false,
		"compare exclusive assigned support with non-exclusive direct support offline")
	nodeFeaturesJSON := flag.Bool("node-features-json", false,
		"emit factual per-MD5 features without graph traversal or selection policy")
	eventPlannerJSON := flag.Bool("event-planner-json", false,
		"replay order-independent event-wide primary and direct substitution planning")
	cumulative := flag.Bool("cumulative", false,
		"with event-planner-json, compare bounded multi-clip direct coverage with anchored selection")
	cumulativeScout := flag.Bool("cumulative-scout", false,
		"with event-planner-json, list retained hash-only multi-clip coverage cases needing pixel review")
	pixelFeatures := flag.String("pixel-features", "",
		"optional local video-pixel-features-v2 JSON; requires node-features-json or event-planner-json")
	presentationEvidence := flag.String("presentation-evidence", "",
		"optional concatenated Gemma 4 12B benchmark NDJSON; requires event-planner-json")
	presentationJSON := flag.Bool("presentation-json", false,
		"audit quality-first primary selection and graph-aware gap candidates offline")
	coverageSweepJSON := flag.Bool("coverage-sweep-json", false,
		"replay quality-first presentation with exhaustive direct-section coverage tolerances")
	coveragePairJSON := flag.Bool("coverage-pair-json", false,
		"measure exhaustive direct-section coverage for a reviewed-pair JSON corpus")
	flag.Parse()
	if (*cumulative || *cumulativeScout) && !*eventPlannerJSON {
		return fmt.Errorf("cumulative and cumulative-scout require event-planner-json")
	}
	if *cumulative && *cumulativeScout {
		return fmt.Errorf("cumulative and cumulative-scout are separate reports")
	}
	if *cumulativeScout && (*pixelFeatures != "" || *presentationEvidence != "") {
		return fmt.Errorf("cumulative-scout is hash-only; pixel and presentation evidence belong to cumulative replay")
	}
	if *pixelFeatures != "" && !*nodeFeaturesJSON && !*eventPlannerJSON {
		return fmt.Errorf("pixel-features requires node-features-json or event-planner-json")
	}
	if *presentationEvidence != "" && !*eventPlannerJSON {
		return fmt.Errorf("presentation-evidence requires event-planner-json")
	}
	if err := validateEventPlannerFlags(*eventPlannerJSON, *nodeFeaturesJSON, *presentationJSON,
		*reviewCSV, *overlapJSON, *pairCorpus, *restorationJSON, *popularityJSON,
		*directSupportJSON, *coverageSweepJSON, *coveragePairJSON); err != nil {
		return err
	}
	if err := validateNodeFeatureFlags(*nodeFeaturesJSON, *presentationJSON, *reviewCSV, *overlapJSON,
		*pairCorpus, *restorationJSON, *popularityJSON, *directSupportJSON, *coverageSweepJSON,
		*coveragePairJSON, *eventPlannerJSON); err != nil {
		return err
	}
	if err := validateCoverageSweepFlags(*coverageSweepJSON, *presentationJSON, *reviewCSV, *overlapJSON,
		*pairCorpus, *restorationJSON, *popularityJSON, *directSupportJSON, *coveragePairJSON,
		*eventPlannerJSON); err != nil {
		return err
	}
	if err := validateCoveragePairFlags(*coveragePairJSON, *coverageSweepJSON, *presentationJSON, *reviewCSV,
		*overlapJSON, *pairCorpus, *restorationJSON, *popularityJSON, *directSupportJSON,
		*eventPlannerJSON); err != nil {
		return err
	}
	if err := validatePresentationFlags(*presentationJSON, *reviewCSV, *overlapJSON, *pairCorpus,
		*restorationJSON, *popularityJSON, *directSupportJSON, *coverageSweepJSON,
		*eventPlannerJSON); err != nil {
		return err
	}
	if err := validateDirectSupportFlags(*directSupportJSON, *popularityJSON, *restorationJSON,
		*reviewCSV, *overlapJSON, *pairCorpus, *eventPlannerJSON); err != nil {
		return err
	}
	if err := validatePopularityFlags(*popularityJSON, *restorationJSON, *reviewCSV,
		*overlapJSON, *pairCorpus, *eventPlannerJSON); err != nil {
		return err
	}
	if err := validateRestorationFlags(*restorationJSON, *reviewCSV, *overlapJSON, *pairCorpus,
		*eventPlannerJSON); err != nil {
		return err
	}
	if err := validateOverlapFlags(*reviewCSV, *overlapJSON, *pairCorpus, *eventPlannerJSON); err != nil {
		return err
	}
	if *pairCorpus {
		return writePairCorpusOverlapJSON(os.Stdout, os.Stdin)
	}
	if *coveragePairJSON {
		return writeCoveragePairJSON(os.Stdout, os.Stdin)
	}
	if *maxPermutations < 1 {
		return fmt.Errorf("max-permutations must be positive")
	}

	assets, err := readAssets(os.Stdin)
	if err != nil {
		return err
	}
	if len(assets) == 0 {
		return fmt.Errorf("empty asset corpus")
	}
	if *popularityJSON {
		return writePopularityJSON(os.Stdout, assets)
	}
	if *directSupportJSON {
		return writeSupportReport(os.Stdout, assets, true)
	}
	if *nodeFeaturesJSON {
		evidence, readErr := readPixelFeatureEvidence(*pixelFeatures)
		if readErr != nil {
			return readErr
		}
		return writeNodeFeaturesJSON(os.Stdout, assets, evidence)
	}
	if *eventPlannerJSON {
		if *cumulativeScout {
			return writeCumulativeScoutJSON(os.Stdout, assets)
		}
		evidence, readErr := readPixelFeatureEvidence(*pixelFeatures)
		if readErr != nil {
			return readErr
		}
		presentation, readErr := readPresentationFeatureEvidence(*presentationEvidence)
		if readErr != nil {
			return readErr
		}
		return writeEventPlannerJSON(os.Stdout, assets, evidence, presentation, *cumulative)
	}
	if *presentationJSON {
		return writePresentationJSON(os.Stdout, assets)
	}
	if *coverageSweepJSON {
		return writeCoverageSweepJSON(os.Stdout, assets)
	}
	if *restorationJSON {
		return writeRestorationJSON(os.Stdout, assets, *maxPermutations)
	}
	if *overlapJSON {
		return writeOverlapJSON(os.Stdout, assets)
	}
	result := analyze(assets, *maxPermutations)
	if *reviewCSV {
		return writeReviewCSV(os.Stdout, result)
	}
	printReport(os.Stdout, result, *detailLimit)
	return nil
}

// validateRestorationFlags gives the topology experiment a distinct output
// contract; it cannot silently replace a review or overlap report.
func validateRestorationFlags(restoration, review, overlap, pair bool, other ...bool) error {
	conflict := review || overlap || pair
	for _, value := range other {
		conflict = conflict || value
	}
	if restoration && conflict {
		return fmt.Errorf("restoration-json cannot be combined with review-csv, overlap-json or pair-corpus")
	}
	return nil
}

// validateOverlapFlags prevents ambiguous output modes or accidental JSON-as-CSV reads.
func validateOverlapFlags(reviewCSV, overlapJSON, pairCorpus bool, other ...bool) error {
	conflict := overlapJSON
	for _, value := range other {
		conflict = conflict || value
	}
	if reviewCSV && conflict {
		return fmt.Errorf("review-csv and overlap-json are mutually exclusive")
	}
	if pairCorpus && !overlapJSON {
		return fmt.Errorf("pair-corpus requires overlap-json")
	}
	return nil
}
