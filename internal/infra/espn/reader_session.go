// One reader session applies contiguous native messages atomically and reports catch-up independently of replay provenance.
package espn

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/gorilla/websocket"
)

// readerMessage models only the observed native control fields; unknown data is not interpreted.
type readerMessage struct {
	Op      string `json:"op"`
	RC      int    `json:"rc"`
	SID     string `json:"sid"`
	Topic   string `json:"tc"`
	MID     int64  `json:"mid"`
	Payload string `json:"pl"`
	Last    bool   `json:"lt"`
	UseCDN  bool   `json:"useCDN"`
}

// parseReaderMessage rejects ambiguous or nullable control fields before session state changes.
func parseReaderMessage(raw []byte) (readerMessage, error) {
	var m readerMessage
	if len(raw) > readerMaxFrameBytes || !utf8.Valid(raw) || !uniqueJSON(raw) {
		return m, &ReaderError{Reason: FailureProtocol}
	}
	fields, err := asObject(raw)
	if err != nil || json.Unmarshal(raw, &m) != nil {
		return m, &ReaderError{Reason: FailureProtocol}
	}
	for _, key := range []string{"op", "rc", "sid", "tc", "mid", "pl", "lt", "useCDN"} {
		if value, present := fields[key]; present && absent(value) {
			return m, &ReaderError{Reason: FailureProtocol}
		}
	}
	if len(m.Op) != 1 || len(m.SID) > 256 || strings.ContainsFunc(m.SID, unicode.IsControl) || len(m.Topic) > 128 {
		return m, &ReaderError{Reason: FailureProtocol}
	}
	return m, nil
}

// sendReader bounds explicit writes; Gorilla's automatic ping replies use their own control-write deadline.
func sendReader(ws *websocket.Conn, value any) error {
	if ws.SetWriteDeadline(time.Now().Add(10*time.Second)) != nil {
		return &ReaderError{Reason: FailureTransport}
	}
	if ws.WriteJSON(value) != nil {
		return &ReaderError{Reason: FailureTransport}
	}
	if ws.SetWriteDeadline(time.Time{}) != nil {
		return &ReaderError{Reason: FailureTransport}
	}
	return nil
}

// session owns socket and raw state; normalization succeeds before any document/MID commit.
func (r *Reader) session(ctx context.Context, topic ReaderTopic, name string, continuity uint64, emit func(ReaderUpdate) error) (last ReaderUpdate, stable bool, err error) {
	raw, err := r.readHTTP(ctx, r.discover, "discovery", 16<<10)
	if err != nil {
		return last, false, err
	}
	endpoint, err := readerDiscoveryEndpoint(raw)
	if err != nil {
		return last, false, err
	}
	dialCtx, cancel := context.WithTimeout(ctx, readerHTTPTimeout)
	ws, response, err := r.dial(dialCtx, endpoint)
	cancel()
	if err != nil {
		if response != nil {
			if response.Body != nil {
				_ = response.Body.Close()
			}
			return last, false, readerStatusError(response.StatusCode, response.Header.Get("Retry-After"))
		}
		return last, false, &ReaderError{Reason: FailureTransport}
	}
	defer func() { _ = ws.Close() }()
	ws.SetReadLimit(readerMaxFrameBytes)
	stopClose := context.AfterFunc(ctx, func() { _ = ws.Close() })
	defer stopClose()
	if err := sendReader(ws, map[string]string{"op": "C"}); err != nil {
		return last, false, err
	}
	catchUpUntil := time.Now().Add(r.catchUpTimeout)
	lastLiveness := time.Now()
	var readySince time.Time
	defer func() { stable = !readySince.IsZero() && time.Since(readySince) >= readerMaxReconnect }()
	var document json.RawMessage
	var version, checkpointMID int64
	var sid string
	subscribed, ready, replay := false, false, true
	setDeadline := func() error {
		deadline := lastLiveness.Add(r.idleTimeout)
		if !ready && catchUpUntil.Before(deadline) {
			deadline = catchUpUntil
		}
		if ws.SetReadDeadline(deadline) != nil {
			return &ReaderError{Reason: FailureTransport}
		}
		return nil
	}
	heartbeat := func() error {
		lastLiveness = time.Now().UTC()
		update := last
		update.Continuity, update.ReceivedAt, update.WireReceivedAt = continuity, lastLiveness, lastLiveness
		update.Delivery, update.Snapshot = DeliveryHeartbeat, nil
		if update.State == "" {
			update.State, update.Baseline = ReaderCatchingUp, true
		}
		if err := emit(update); err != nil {
			return readerSinkError{err}
		}
		return setDeadline()
	}
	// Control handlers execute on the read goroutine, so they share the same
	// liveness clock without racing session state or extending catch-up forever.
	ws.SetPingHandler(func(payload string) error {
		if err := heartbeat(); err != nil {
			return err
		}
		return ws.WriteControl(websocket.PongMessage, []byte(payload), time.Now().Add(10*time.Second))
	})
	ws.SetPongHandler(func(string) error { return heartbeat() })
	for {
		if err := setDeadline(); err != nil {
			return last, false, err
		}
		_, wire, err := ws.ReadMessage()
		if err != nil {
			var sinkErr readerSinkError
			if errors.As(err, &sinkErr) {
				return last, false, sinkErr
			}
			if ne, ok := err.(net.Error); ok && ne.Timeout() {
				kind := FailureIdle
				if !ready && !time.Now().Before(catchUpUntil) {
					kind = FailureCatchUp
				}
				return last, false, &ReaderError{Reason: kind}
			}
			return last, false, &ReaderError{Reason: FailureTransport}
		}
		m, err := parseReaderMessage(wire)
		if err != nil {
			return last, false, err
		}
		received := time.Now().UTC()
		switch m.Op {
		case "B", "M", "C", "S", "H", "R", "P", "I":
		default:
			return last, false, &ReaderError{Reason: FailureProtocol}
		}
		if m.Op != "B" && m.Op != "M" && m.Op != "C" && m.Topic != name {
			continue
		}
		if m.RC < 0 || m.RC > 599 {
			return last, false, &ReaderError{Reason: FailureProtocol}
		}
		if m.RC != 0 && m.RC != 200 {
			failure := &ReaderError{Reason: FailureProtocol, ProtocolRC: m.RC}
			if m.RC == 401 || m.RC == 403 {
				failure.Reason = FailureAccess
			}
			if m.RC == 429 {
				failure.Reason = FailureRateLimited
			}
			return last, false, failure
		}
		if m.Op != "C" && m.SID != "" && m.SID != sid {
			return last, false, &ReaderError{Reason: FailureProtocol}
		}
		lastLiveness = received
		switch m.Op {
		case "B":
			if err := heartbeat(); err != nil {
				return last, false, err
			}
		case "M":
			return last, false, &ReaderError{Reason: FailureMaintenance}
		case "C":
			if m.RC != 200 || m.SID == "" || sid != "" {
				return last, false, &ReaderError{Reason: FailureProtocol}
			}
			sid = m.SID
			if err := sendReader(ws, map[string]string{"op": "S", "sid": sid, "tc": name}); err != nil {
				return last, false, err
			}
		case "S":
			if m.RC != 200 || sid == "" || subscribed {
				return last, false, &ReaderError{Reason: FailureProtocol}
			}
			subscribed = true
		case "H", "R", "P", "I":
			if !subscribed || m.MID < 1 || m.MID > 999999999999 || (m.SID != "" && m.SID != sid) {
				return last, false, &ReaderError{Reason: FailureProtocol}
			}
			if m.MID <= version {
				continue
			}
			update := ReaderUpdate{Continuity: continuity, WireMID: m.MID, CheckpointMID: checkpointMID, WireReceivedAt: received}
			var next json.RawMessage
			if m.Op == "H" {
				if m.Payload != readerCheckpointURL(name, m.MID) {
					return last, false, &ReaderError{Reason: FailureProtocol}
				}
				// A new anchor revokes readiness before its network request.
				if ready {
					ready = false
					readySince = time.Time{}
					catchUpUntil = time.Now().Add(r.catchUpTimeout)
					last.State = ReaderCatchingUp
					last.Delivery = DeliverySession
					last.Snapshot = nil
					last.Baseline = true
					last.ReceivedAt = received
					if err := emit(last); err != nil {
						return last, false, readerSinkError{err}
					}
				}
				fetchCtx, stopFetch := context.WithDeadline(ctx, catchUpUntil)
				next, err = r.readHTTP(fetchCtx, r.checkpoint(name, m.MID), "checkpoint", maxDocumentBytes)
				stopFetch()
				if err != nil {
					if ctx.Err() == nil && !time.Now().Before(catchUpUntil) {
						return last, false, &ReaderError{Reason: FailureCatchUp}
					}
					return last, false, err
				}
				checkpointMID = m.MID
				update.CheckpointMID = checkpointMID
				update.Delivery, update.Baseline = DeliveryCheckpoint, true
				replay = true
			} else {
				if version == 0 || m.MID != version+1 {
					return last, false, &ReaderError{Reason: FailureSequence}
				}
				if m.Op == "I" && m.UseCDN {
					return last, false, &ReaderError{Reason: FailureProtocol}
				}
				if m.Op == "R" && ready {
					ready = false
					replay = true
					readySince = time.Time{}
					catchUpUntil = time.Now().Add(r.catchUpTimeout)
					last.State = ReaderCatchingUp
					last.Delivery = DeliverySession
					last.Snapshot = nil
					last.Baseline = true
					last.ReceivedAt = received
					if err := emit(last); err != nil {
						return last, false, readerSinkError{err}
					}
				}
				next = document
				if m.Op != "I" {
					target, cdn, decodeErr := readerCheckpointVersion(m.Payload, m.UseCDN, name, m.MID)
					if decodeErr != nil {
						return last, false, &ReaderError{Reason: FailurePayload}
					}
					if cdn {
						fetchCtx, stopFetch := context.WithCancel(ctx)
						if !ready {
							stopFetch()
							fetchCtx, stopFetch = context.WithDeadline(ctx, catchUpUntil)
						}
						next, err = r.readHTTP(fetchCtx, r.checkpoint(name, target), "cdn_checkpoint", maxDocumentBytes)
						stopFetch()
						if err != nil {
							if !ready && ctx.Err() == nil && !time.Now().Before(catchUpUntil) {
								return last, false, &ReaderError{Reason: FailureCatchUp}
							}
							return last, false, err
						}
						checkpointMID = target
						update.CheckpointMID = target
					} else {
						patch, decodeErr := decodeReaderPayload(m.Payload)
						if decodeErr != nil {
							return last, false, &ReaderError{Reason: FailurePayload}
						}
						next, err = applyReaderPatch(document, patch)
						if err != nil {
							return last, false, &ReaderError{Reason: FailurePayload}
						}
					}
				}
				update.Baseline = m.Op == "R" || (m.Op == "I" && replay)
				switch m.Op {
				case "R":
					update.Delivery = DeliveryReplay
				case "P":
					update.Delivery = DeliveryLive
				case "I":
					update.Delivery = DeliveryNoop
				}
			}
			if !ready && !time.Now().Before(catchUpUntil) {
				return last, false, &ReaderError{Reason: FailureCatchUp}
			}
			if m.Op != "I" {
				decoded, decodeErr := Decode(next)
				if decodeErr != nil || decoded.Observation.Match.Ref.ID != topic.MatchID || decoded.Observation.Match.Competition.Slug != topic.League {
					return last, false, &ReaderError{Reason: FailureDocument}
				}
				update.Snapshot = &decoded
			}
			update.ReceivedAt = time.Now().UTC()
			if ctx.Err() != nil {
				return last, false, ctx.Err()
			}
			if !ready && !time.Now().Before(catchUpUntil) {
				return last, false, &ReaderError{Reason: FailureCatchUp}
			}
			// The replay's last frame can be historical AND establish catch-up.
			if m.Op != "H" && (m.Op == "P" || m.Last) {
				ready = true
				replay = false
				if readySince.IsZero() {
					readySince = update.ReceivedAt
				}
			}
			update.State = ReaderCatchingUp
			if ready {
				update.State = ReaderReady
			}
			document, version = next, m.MID
			last = update
			if err := emit(update); err != nil {
				return last, false, readerSinkError{err}
			}
		default:
			return last, false, &ReaderError{Reason: FailureProtocol}
		}
	}
}
