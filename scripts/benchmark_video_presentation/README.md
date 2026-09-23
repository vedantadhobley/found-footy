# Gemma 4 12B video-presentation benchmark

This isolated tool measures whether `gemma-4-12b` can identify bounded visual
presentation facts from three chronological stills of one clip. It does not
rank clips, access PostgreSQL or Garage, call Temporal, publish NATS messages,
or change runtime prompts.

The prompt distinguishes persistent structural framing, native broadcast
graphics, third-party watermarks, persistent editorial overlays and transient
graphics. An element is persistent only when the same spatial element appears
in all three stills. The model may compare frames to establish persistence but
must not infer a missing element.

The manifest is a JSON array. Each sample has a unique `name`, `provenance`,
exactly three local JPEG or PNG `images`, and optional `gold` expectations:

```json
[
  {
    "name": "natural-watermark",
    "provenance": "retained original clip; stills at 25%, 50%, 75%",
    "images": ["/media/a.jpg", "/media/b.jpg", "/media/c.jpg"],
    "gold": {
      "capture_type": "direct_broadcast",
      "structural_frame": "none",
      "transient_graphics": false,
      "required_marks": [
        {"kind": "third_party_watermark", "text_contains": "example"}
      ],
      "forbidden_persistent_text": ["one-frame banner"]
    }
  }
]
```

Omitted gold fields are not scored. Gold is evaluated after inference and is
never sent to the model. Differences remain in the output for human review.

The executable requires `--run-model`, an explicit manifest and new output
path, and the published gateway. It rejects every model ID except
`gemma-4-12b`. `--reasoning both` runs `none` then `high` for every sample;
requests are sequential, use explicit temperature zero, have a 60-second
deadline and are never retried. The output is append-only NDJSON opened with
exclusive creation. Every record binds the prompt, schema and images by SHA-256.

Run through the pinned Go toolchain container with the input directory mounted
read-only. Do not load a production environment file. Synthetic controls test
the stated persistence rule; they are not natural-video accuracy evidence.

The September 20 qualified `none` snapshot is preserved in
[`testdata/presentation-results-20260920.ndjson`](./testdata/presentation-results-20260920.ndjson).
It is an experiment record, not a golden assertion that every returned label is
desirable. The tests bind it to the exact prompt/schema and completion shape;
they do not require future models to reproduce its classifications.

The expanded natural pass is preserved separately from its idle-gateway
follow-up. The [original pass](./testdata/presentation-results-natural-expanded-20260920.ndjson)
keeps seven caller deadlines; the [follow-up](./testdata/presentation-results-natural-expanded-followup-20260920.ndjson)
contains only those seven cases and keeps their later completed responses.
Tests require both records to retain their exact completion and error shapes.

The September 21 primary-candidate screen is preserved in four sequential
batches ([one](./testdata/presentation-results-primary-candidates-20260921-1.ndjson),
[two](./testdata/presentation-results-primary-candidates-20260921-2.ndjson),
[three](./testdata/presentation-results-primary-candidates-20260921-3.ndjson),
and [four](./testdata/presentation-results-primary-candidates-20260921-4.ndjson)).
All 37 calls completed against an idle gateway. The results are factual model
observations, not accepted keeper labels or proof that an unreported defect is
absent.
