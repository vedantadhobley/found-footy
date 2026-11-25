// Exact staged bytes and extracted images establish reusable inference identity before acquisition.
package vision

import (
	"context"
	"crypto/md5" //nolint:gosec // Existing raw-file identity is not an authentication primitive.
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"

	dvision "github.com/vedantadhobley/found-footy/internal/domain/vision"
	"github.com/vedantadhobley/found-footy/internal/infra/llm"
)

// prepareObservation verifies staged media and exact images; sample coincidence alone never authorizes reuse.
func (a *Activities) prepareObservation(ctx context.Context, in ObserveClipInput) (dvision.ObservationBinding, llm.ChatRequest, error) {
	var binding dvision.ObservationBinding
	var request llm.ChatRequest
	dir, err := os.MkdirTemp(a.ScratchDir, "observation-*")
	if err != nil {
		return binding, request, visionFailure(FailureScratch, err)
	}
	defer func() { _ = os.RemoveAll(dir) }()
	path := filepath.Join(dir, "clip.mp4")
	if err := a.fetchObservationMedia(ctx, in.Clip, path); err != nil {
		return binding, request, visionFailure(FailureFetch, err)
	}
	meta, err := a.FFmpeg.ProbeMetadata(ctx, path)
	if err != nil {
		return binding, request, visionFailure(FailureProbe, err)
	}
	contract, err := in.Policy.Contract()
	if err != nil {
		return binding, request, invalidObservation(err)
	}
	identity, err := dvision.ObservationMediaIdentity(in.Clip.MD5, in.Clip.MediaFingerprint)
	if err != nil {
		return binding, request, invalidObservation(err)
	}
	manifest := dvision.ObservationManifest{
		Version: dvision.ObservationVersion, MediaIdentity: identity, Contract: contract,
	}
	positions := make([]float64, len(in.Policy.FrameFractions))
	images := make([]llm.ChatImage, 0, len(positions))
	for i, fraction := range in.Policy.FrameFractions {
		positions[i] = fraction * meta.DurationSecs
		if in.Binding != nil {
			positions[i] = in.Binding.FramePositions[i]
		}
		jpeg, err := a.FFmpeg.ExtractFrame(ctx, path, positions[i], in.Policy.FrameQuality)
		if err != nil {
			return binding, request, visionFailure(FailureExtract, err)
		}
		images = append(images, llm.ChatImage{Data: jpeg, MimeType: "image/jpeg"})
		manifest.Images = append(manifest.Images, dvision.ObservationImage{SHA256: contractDigest(string(jpeg)), MIMEType: "image/jpeg"})
	}
	key, err := manifest.Key()
	if err != nil {
		return binding, request, invalidObservation(err)
	}
	binding = dvision.ObservationBinding{
		Version: dvision.ObservationVersion, EventID: in.Validate.EventID, FixtureID: in.Validate.FixtureID,
		TweetURL: in.Evidence.TweetURL, Key: key, Policy: in.Policy, Manifest: manifest,
		Clip: in.Clip, FramePositions: positions,
		Expected: dvision.Expected{Elapsed: in.Validate.APIElapsed, Extra: in.Validate.APIExtra},
	}
	if in.Binding != nil {
		binding.ObservationID = in.Binding.ObservationID
		if !reflect.DeepEqual(binding, *in.Binding) {
			return binding, request, invalidObservation(fmt.Errorf("prepared observation differs from its immutable binding"))
		}
	}
	if err := binding.ValidatePrepared(); err != nil {
		return binding, request, invalidObservation(err)
	}
	return binding, observationRequest(in.Policy, images), nil
}

// fetchObservationMedia checks the upstream raw-file identity while copying, with no second file pass.
func (a *Activities) fetchObservationMedia(ctx context.Context, clip dvision.ObservationClip, path string) error {
	rc, _, err := a.S3.Download(ctx, clip.StagingKey)
	if err != nil {
		return err
	}
	defer func() { _ = rc.Close() }()
	file, err := os.Create(path)
	if err != nil {
		return err
	}
	digest := md5.New() //nolint:gosec // Mirrors the existing storage identity.
	size, copyErr := io.Copy(io.MultiWriter(file, digest), rc)
	closeErr := file.Close()
	if copyErr != nil {
		return copyErr
	}
	if closeErr != nil {
		return closeErr
	}
	if hex.EncodeToString(digest.Sum(nil)) != clip.MD5 || size != clip.SizeBytes {
		return fmt.Errorf("staged observation media differs from its recorded file identity")
	}
	return nil
}
