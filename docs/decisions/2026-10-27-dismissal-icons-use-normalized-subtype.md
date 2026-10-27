# Dismissal icons use a normalized subtype

Date: 2026-10-27

## Decision

Add `presentation.dismissal_type` to the existing event presentation, including
events nested in fixture snapshots, targeted fixture reads and search results.
The backend computes it from existing stored data:

- `second_yellow`: a card with explicit combined-card detail.
- `unspecified`: any other tracked card; this is not proof of a straight red.
- `null`: a non-card event. Emit the key explicitly, without `omitempty`.

Keep `kind: red_card` and the existing label contract. One classifier supplies
both the label and normalized subtype, so consumers do not parse provider
strings or use English text as a machine discriminator. Removal, discovery
phase, video availability and player nullability do not change the subtype.

This extends the [initial text-label decision](./2026-10-26-dismissal-labels-require-explicit-provider-detail.md).
Its evidence limits still apply: generic red cards, booking history and foul
comments do not establish subtype. No new stored column, migration, workflow,
NATS subject, invalidation payload or event identity is needed.

## Consumer handoff and rollout

For `kind: red_card`, render a yellow card slightly offset behind a red card
only when `presentation.dismissal_type` is `second_yellow`. Otherwise keep the
single red icon. Continue to display and use `presentation.label` for accessible
text; generic reds must not be described as confirmed straight reds.

The additive TypeScript field is
`dismissal_type?: 'second_yellow' | 'unspecified' | null` during consumer
cutover. A missing, null or unrecognized value must retain the single red icon
for a red-card event, not trigger inference. Non-card events get no card icon.

Preserve the field through the BFF and all event replacement paths. Existing
`fixture.update` and `event.update` handling refetches the authoritative REST
projection; no new subscription or SSE shape is required. Subtype refinement
already uses the fixture metadata update path.

Deploy the additive producer before enabling the consumer rendering. The
October 26 application release `af7934f8` supplies the label but not this field;
source implementation alone is not proof that production exposes it. No
historical backfill or synthetic production event is required for this change.

Regression coverage pins explicit/generic/unknown detail, null serialization,
removed-event classification and consistency across all four REST read paths.

## Deployment evidence

User-approved production release
`0c6a8837857c90df7ddb24061724d283f5892ad4` completed at 08:15:29 UTC on
October 27. Clean-source fast gates, image builds and the non-root permission
smoke passed. Pending Twitter and ESPN work was excluded from the checkout.
No migration, durable-infrastructure change or frontend deployment was made.

All four application processes reported that release with zero restarts;
API/worker health, healthy idle Twitter and new workflow/vision pollers passed.
Read-only checks verified explicit subtype/null serialization through the
production snapshot, fixture refetch, event refetch and search endpoints.

No retained explicit combined-card row existed at preflight. Generic red cards
returned `unspecified` and non-card events returned explicit null. The positive
`second_yellow` path has regression coverage; natural combined-card presentation
and the stacked consumer icon still need live acceptance after consumer rollout.
