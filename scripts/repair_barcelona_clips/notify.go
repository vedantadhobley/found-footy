// Publish only the two approved Barcelona repair invalidations after SQL verification.
//go:build ignore

package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"time"

	"github.com/google/uuid"
	"github.com/vedantadhobley/found-footy/internal/config"
	"github.com/vedantadhobley/found-footy/internal/infra/event"
	"github.com/vedantadhobley/found-footy/internal/infra/nats"
	"github.com/vedantadhobley/found-footy/internal/observability/logging"
	"github.com/vedantadhobley/found-footy/internal/observability/metrics"
)

// main requires an explicit mode; running or compiling this file does not grant approval.
func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// run checks connectivity or publishes the fixed two-event correction scope.
func run() error {
	if len(os.Args) != 2 || (os.Args[1] != "--check" && os.Args[1] != "--publish-approved") {
		return fmt.Errorf("explicit --check or --publish-approved required")
	}
	conn, err := nats.New(context.Background(), config.NATSConfig{
		URL: "nats://nats:4222", ClientName: "found-footy-barcelona-two-clips-repair",
		ConnectTimeout: 5 * time.Second, ReconnectWait: time.Second, MaxReconnects: 0,
	}, nats.RegisterMetrics(metrics.New(), &logging.TestEmitter{}))
	if err != nil {
		return err
	}
	defer conn.Close()
	if err := conn.FlushTimeout(5 * time.Second); err != nil {
		return err
	}
	if os.Args[1] == "--check" {
		fmt.Println("NATS_CONNECTION_CHECK_PASS; nothing published")
		return nil
	}
	const subject = "found-footy.prod.event.update"
	sub, err := conn.SubscribeSync(subject)
	if err != nil {
		return err
	}
	if err := conn.FlushTimeout(5 * time.Second); err != nil {
		return err
	}
	pub, err := event.NewPublisher(conn, "prod")
	if err != nil {
		return err
	}
	for _, id := range []string{"96a507f2-ad12-48cb-bac4-044e63a6ef38", "c1499da3-81a4-4c9b-9a8d-72ca551d3bce"} {
		if err := pub.PublishEventUpdate(uuid.MustParse(id), 1570385); err != nil {
			return err
		}
		if err := conn.FlushTimeout(5 * time.Second); err != nil {
			return err
		}
		msg, err := sub.NextMsg(5 * time.Second)
		if err != nil {
			return err
		}
		var envelope struct {
			event.Envelope
			Payload struct {
				EventID   string `json:"event_id"`
				FixtureID int64  `json:"fixture_id"`
			} `json:"payload"`
		}
		if err := json.Unmarshal(msg.Data, &envelope); err != nil {
			return err
		}
		if envelope.Subject != subject || envelope.Source != "found-footy-prod" || envelope.Version != 1 || envelope.Payload.EventID != id || envelope.Payload.FixtureID != 1570385 {
			return fmt.Errorf("unexpected broker envelope")
		}
		fmt.Printf("NATS_REPAIR_PUBLISHED %s\n", msg.Data)
	}
	return nil
}
