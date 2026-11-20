// Publish the single approved November 20 metadata-repair invalidation through the normal producer.
//go:build ignore

package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"slices"
	"time"

	"github.com/vedantadhobley/found-footy/internal/config"
	"github.com/vedantadhobley/found-footy/internal/infra/event"
	"github.com/vedantadhobley/found-footy/internal/infra/nats"
	"github.com/vedantadhobley/found-footy/internal/observability/logging"
	"github.com/vedantadhobley/found-footy/internal/observability/metrics"
)

const (
	operation       = "ff-metadata-20261120"
	fixtureCount    = 54
	manifestLimit   = 16 << 10
	observationCap  = 256
	brokerTimeout   = 5 * time.Second
	approvedNATSURL = "nats://nats:4222"
)

// repairManifest restricts notification to the complete, checksum-pinned fixture batch.
type repairManifest struct {
	Operation  string  `json:"operation"`
	FixtureIDs []int64 `json:"fixture_ids"`
}

// main reports an explicit terminal result without retrying a possibly published invalidation.
func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// run validates the approved input before connecting; only publish-approved can emit one fixture update.
func run() error {
	flags := flag.NewFlagSet(operation, flag.ContinueOnError)
	check := flags.Bool("check", false, "validate the manifest and check NATS without publishing")
	publish := flags.Bool("publish-approved", false, "publish the separately approved metadata-repair batch once")
	manifestPath := flags.String("manifest", "", "path to the approved metadata-repair manifest")
	expectedHash := flags.String("expected-sha256", "", "SHA-256 of the exact approved manifest bytes")
	if err := flags.Parse(os.Args[1:]); err != nil {
		return err
	}
	if *check == *publish || flags.NArg() != 0 || *manifestPath == "" {
		return errors.New("require exactly one of --check/--publish-approved, --manifest and --expected-sha256")
	}
	manifest, digest, err := readManifest(*manifestPath, *expectedHash)
	if err != nil {
		return err
	}
	if os.Getenv("NATS_URL") != approvedNATSURL {
		return errors.New("connection configuration changed")
	}
	conn, err := nats.New(context.Background(), config.NATSConfig{
		URL: approvedNATSURL, ClientName: "found-footy-metadata-repair-20261120",
		ConnectTimeout: brokerTimeout, ReconnectWait: time.Second, MaxReconnects: 0,
	}, nats.RegisterMetrics(metrics.New(), &logging.TestEmitter{}))
	if err != nil {
		return err
	}
	defer conn.Close()
	if err := conn.FlushTimeout(brokerTimeout); err != nil {
		return err
	}
	if *check {
		fmt.Printf("NATS_CONNECTION_CHECK_PASS operation=%s fixtures=%d manifest_sha256=%s; nothing published\n", operation, len(manifest.FixtureIDs), digest)
		return nil
	}
	subject := event.TopicFixtureUpdate.Wire("prod")
	sub, err := conn.SubscribeSync(subject)
	if err != nil {
		return err
	}
	defer func() { _ = sub.Unsubscribe() }()
	if err := sub.SetPendingLimits(observationCap, 1<<20); err != nil {
		return err
	}
	if err := conn.FlushTimeout(brokerTimeout); err != nil {
		return err
	}
	pub, err := event.NewPublisher(conn, "prod")
	if err != nil {
		return err
	}
	if err := pub.PublishFixtureUpdate(manifest.FixtureIDs); err != nil {
		return err
	}
	if err := conn.FlushTimeout(brokerTimeout); err != nil {
		return fmt.Errorf("publish attempted but flush failed; do not automatically republish: %w", err)
	}
	deadline := time.Now().Add(brokerTimeout)
	for observed := 0; observed < observationCap; observed++ {
		remaining := time.Until(deadline)
		if remaining <= 0 {
			break
		}
		msg, err := sub.NextMsg(remaining)
		if err != nil {
			return fmt.Errorf("published but exact broker receipt not confirmed; do not automatically republish: %w", err)
		}
		if msg.Subject != subject || !matchesRepairEnvelope(msg.Data, subject, manifest.FixtureIDs) {
			continue
		}
		fmt.Printf("NATS_REPAIR_PUBLISHED operation=%s manifest_sha256=%s %s\n", operation, digest, msg.Data)
		return nil
	}
	return errors.New("published but exact broker receipt exceeded its bound; do not automatically republish")
}

// readManifest checks exact bytes before strict decoding and rejects any scope beyond the approved unique fixture batch.
func readManifest(path, expectedHash string) (repairManifest, string, error) {
	var manifest repairManifest
	expected, err := hex.DecodeString(expectedHash)
	if err != nil || len(expected) != sha256.Size {
		return manifest, "", errors.New("expected-sha256 must contain exactly 64 hexadecimal characters")
	}
	info, err := os.Lstat(path)
	if err != nil {
		return manifest, "", fmt.Errorf("inspect manifest: %w", err)
	}
	if !info.Mode().IsRegular() || info.Size() > manifestLimit {
		return manifest, "", errors.New("manifest must be a bounded regular file")
	}
	file, err := os.Open(path)
	if err != nil {
		return manifest, "", fmt.Errorf("open manifest: %w", err)
	}
	defer func() { _ = file.Close() }()
	info, err = file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return manifest, "", errors.New("manifest changed before reading")
	}
	raw, err := io.ReadAll(io.LimitReader(file, manifestLimit+1))
	if err != nil || len(raw) > manifestLimit {
		return manifest, "", errors.New("manifest read failed or exceeded its bound")
	}
	digest := sha256.Sum256(raw)
	if !bytes.Equal(digest[:], expected) {
		return manifest, "", errors.New("manifest SHA-256 does not match the approved bytes")
	}
	if err := decodeExactJSON(raw, &manifest); err != nil {
		return manifest, "", fmt.Errorf("invalid manifest: %w", err)
	}
	if manifest.Operation != operation || len(manifest.FixtureIDs) != fixtureCount {
		return manifest, "", errors.New("manifest operation or fixture count does not match the approved repair")
	}
	seen := make(map[int64]bool, fixtureCount)
	for _, id := range manifest.FixtureIDs {
		if id <= 0 || seen[id] {
			return manifest, "", errors.New("manifest fixture IDs must be positive and unique")
		}
		seen[id] = true
	}
	return manifest, hex.EncodeToString(digest[:]), nil
}

// decodeExactJSON refuses unknown fields and trailing values without accepting a partially decoded document.
func decodeExactJSON(raw []byte, target any) error {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return err
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		return errors.New("unexpected trailing JSON content")
	}
	return nil
}

// matchesRepairEnvelope decodes the standard envelope with its typed payload and requires the full ordered repair batch.
func matchesRepairEnvelope(raw []byte, subject string, expectedIDs []int64) bool {
	if len(raw) > manifestLimit {
		return false
	}
	payload := event.FixtureUpdatePayload{}
	envelope := event.Envelope{Payload: &payload}
	if decodeExactJSON(raw, &envelope) != nil {
		return false
	}
	return envelope.Subject == subject && envelope.Source == "found-footy-prod" && envelope.Version == 1 &&
		slices.Equal(payload.FixtureIDs, expectedIDs)
}
