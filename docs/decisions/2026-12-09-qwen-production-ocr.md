# Use Qwen for production OCR

Accepted and deployed December 9, 2026. `qwen4-35b-a3b` is the only model
for new production OCR requests. It replaces the model identity in the
[fixed-12B decision](./2026-11-29-ocr-reuse-assumes-fixed-12b.md), not the
four-hour reuse policy, exact-input checks, independent event evaluation,
or manual revision tracking. There is no second-model fallback.

The [paired benchmark and prompt follow-up](../design/audits/qwen-gemma-clock-comparison-2026-12-09.md#qwen-only-prompt-follow-up)
qualified the prompt in `.env.example` (UTF-8 SHA-256
`e3cf983cc18995b561ceb6791e7df102dc1e7865b82d5fde99c944ca410cbe44`).
Use `VISION_REUSE_MODEL_REVISION=qwen4-35b-a3b-independent-clock-v1`.
No change to the schema, evaluator, sampling, deadlines or concurrency.

The worker-only Compose reload began at 06:42:26 UTC. No active discovery,
current pending candidates or bound OCR remained. Two workers on the same
`28fae773` image passed health, full environment and three task-queue checks.
Only the selected model, prompt and cache epoch changed. Control advertised two
Qwen backend slots at cutover; two workers may submit four calls in aggregate.
Queueing at the gateway is expected. No API, Control, database, Garage or
Twitter service was recreated. Natural OCR acceptance is a separate check.

For a manual rollback, first drain affected work, then restore Gemma's qualified
model and original default prompt with a reviewed Gemma cache epoch on both
workers. Do not delete observations or relabel prior results.
