# LLM assessment options

Answers GitHub issue #13. Date of all reads: 2026-12-09.

Question: what does an optional LLM assessment of a job need? Cover structured output, cost per job, batching, provider independence (Ollama versus hosted APIs), and failure modes.

Labels used below:
- **Queried**: read from the named primary source on 2026-12-09.
- **Estimated**: calculated by us. The basis is stated.

## Summary

- All three hosted providers read (Anthropic, OpenAI, Google) support schema-constrained JSON output. Ollama supports it for local models through its `format` field.
- The cost per job is low. With the token assumptions below, one assessment costs between about $0.0003 and $0.009 (estimated). 1,000 jobs cost between about $0.27 and $9 (estimated).
- Every hosted provider read has batch pricing at half the standard rate. A single user probably does not need it.
- A thin Go interface with one method (`assess(job, profile) -> Assessment`) is enough. The Ollama OpenAI-compatible endpoint lets one adapter cover OpenAI and Ollama.
- Schema-valid output is not correct output. Validate in code, and design for refusal, truncation, and wrong values.

## 1. Structured output support

| Provider | Request field | Source (queried) |
| --- | --- | --- |
| Anthropic | `output_config.format` with `type: "json_schema"` | https://platform.claude.com/docs/en/build-with-claude/structured-outputs |
| OpenAI | `text.format` with `type: "json_schema"` and `strict: true` (Responses API) | https://developers.openai.com/api/docs/guides/structured-outputs |
| Google Gemini | `response_format` with `mime_type: "application/json"` and a `schema` | https://aistudio.google.com/docs/structured-output |
| Ollama | `format` set to `"json"` or to a JSON schema object | https://docs.ollama.com/capabilities/structured-outputs |

Schema limits that matter for a small assessment schema:

- Anthropic: `additionalProperties` must be `false` on objects. Recursive schemas, `oneOf`, and `not` are not supported (use `anyOf`). Unsupported constraints such as `minimum` and `maxLength` are removed by the SDK helpers and moved into the description. The Go SDK accepts a raw JSON schema on the stable API. Passing a Go struct is beta.
- Gemini: `minLength`, `maxLength`, `uniqueItems` and some others are silently stripped, not enforced. Very large or deep schemas return `400 INVALID_ARGUMENT`.
- OpenAI: the guide says only Structured Outputs guarantees schema adherence. JSON mode only guarantees valid JSON. The list of supported schema keywords was in a part of the page that this research did not read.
- Ollama: the docs advise putting the schema in the prompt as well, and setting temperature to 0.

Design consequence: keep the assessment schema flat. Use enums for categories, integers for scores, short strings for reasons. Check ranges in Go, because providers do not enforce them all.

## 2. Cost per job

### Assumptions (estimated)

These token counts are our guess. They are not measured. Measure real prompts before a decision.

- Input: 3,000 tokens per job (instructions about 500, user profile and criteria about 1,000, job text about 1,500).
- Output: 300 tokens per job (scores, verdict, short reasons).
- No reasoning tokens. Models that think produce more output tokens, and the output cost grows with them.
- Formula: `input_tokens x input_price + output_tokens x output_price`, prices per 1M tokens.
- Anthropic notes that Claude 4.7 and later models use a tokenizer that makes about 30% more tokens for the same text than earlier models. Token counts differ by model.

### Prices (queried)

Anthropic, per 1M tokens, source: https://platform.claude.com/docs/en/about-claude/pricing (2026-12-09)

| Model | Input | Output | Batch input | Batch output |
| --- | --- | --- | --- | --- |
| Claude Haiku 5.5 (prompt up to 100,000 tokens) | $0.10 | $0.50 | $0.05 | $0.25 |
| Claude Sonnet 5.5 | $2 | $10 | $1 | $5 |
| Claude Haiku 4.5 | $1 | $5 | $0.50 | $2.50 |

Cache reads: Haiku 5.5 $0.01, Sonnet 5.5 $0.10 per 1M tokens (same source). A 5-minute cache write costs 1.25x the input price. The page says caching pays back after one read.

OpenAI, per 1M tokens, source: https://developers.openai.com/api/docs/pricing (2026-12-09)

| Model | Input | Cached input | Output | Batch input | Batch output |
| --- | --- | --- | --- | --- | --- |
| gpt-5-nano | $0.05 | $0.005 | $0.40 | $0.025 | $0.20 |
| gpt-4o-mini | $0.15 | $0.075 | $0.60 | $0.075 | $0.30 |
| gpt-6-luna (short context) | $0.10 | $0.01 | $0.50 | $0.05 | $0.25 |
| gpt-5-mini | $0.25 | $0.025 | $2.00 | $0.125 | $1.00 |

Google Gemini, per 1M tokens, paid tier, text input, source: https://aistudio.google.com/docs/pricing (2026-12-09)

| Model | Input | Output | Batch input | Batch output |
| --- | --- | --- | --- | --- |
| gemini-2.5-flash-lite | $0.10 | $0.40 | $0.05 | $0.20 |
| gemini-3.5-flash-lite | $0.30 | $2.50 | $0.15 | $1.25 |

The same page lists a free tier for `gemini-2.5-flash-lite` standard use and marks free-tier content as used to improve Google products. Batch is not available on the free tier.

Ollama: no per-token price for local models. The cost is your own hardware and power. Ollama cloud exists, but its structured-output support is stated as missing (see section 4).

### Result (estimated, from the assumptions above)

| Model | Per job | Per 1,000 jobs | Per 1,000 jobs, batch |
| --- | --- | --- | --- |
| gpt-5-nano | $0.00027 | $0.27 | $0.14 |
| gemini-2.5-flash-lite | $0.00042 | $0.42 | $0.21 |
| Claude Haiku 5.5 | $0.00045 | $0.45 | $0.23 |
| gpt-6-luna | $0.00045 | $0.45 | $0.23 |
| gpt-4o-mini | $0.00063 | $0.63 | $0.32 |
| gpt-5-mini | $0.00135 | $1.35 | $0.68 |
| gemini-3.5-flash-lite | $0.00165 | $1.65 | $0.83 |
| Claude Sonnet 5.5 | $0.009 | $9.00 | $4.50 |

Reading: for one user, even the most costly row is a few dollars per thousand jobs. Quality, not price, should pick the model. Prompt caching can lower the input share when the profile and instructions are the same on every call, but at these sizes the saving is small.

Prices change. Store the model name in config and do not hard-code prices.

## 3. Batching

- Anthropic Message Batches: 50% discount on input and output. Up to 100,000 requests or 256 MB per batch. Most batches finish within 1 hour. A batch expires after 24 hours, and expired requests are not billed. Results stay available for 29 days. Each request in a batch needs `max_tokens` of at least 1. Result types include succeeded, errored, canceled, and expired. Source: https://platform.claude.com/docs/en/build-with-claude/batch-processing
- OpenAI and Gemini: the pricing pages list batch rates at half the standard rate (OpenAI: calculated from the listed figures, the page does not state a percentage). Details of their batch APIs (limits, windows) were not read in this research.
- Ollama: no batch API read. Local calls are run one after another or with a small worker pool.

Design consequence: a batch API is asynchronous, so it needs stored state (a batch id and a per-job status) and a poller. For a single user with a few hundred jobs, plain synchronous calls with a small worker pool are simpler and cost cents. Add batching only if the volume or the price shows a need. Keep the `custom_id` equal to the job id so results map back to rows.

## 4. Staying provider-agnostic

Facts (queried):

- Ollama has an OpenAI-compatible API at `http://localhost:11434/v1/`. The API key is required but ignored. It supports `/v1/chat/completions`, JSON mode, `response_format`, and tools. It does not support `tool_choice` or logprobs. Source: https://docs.ollama.com/api/openai-compatibility
- Ollama structured outputs use `format` on the native API. The docs say Ollama cloud does not currently support structured outputs. Source: https://docs.ollama.com/capabilities/structured-outputs
- Each hosted provider names the schema field differently (table in section 1).

Suggested shape (our recommendation):

- One small Go package, for example `backend/internal/assess`, with one method: take a job and the profile, return an `Assessment` struct. This matches the AGENTS.md rule to add an interface only when a second adapter exists. The second adapter exists as soon as both a hosted and a local provider are wanted.
- Two adapters are probably enough: one for the Anthropic Messages API, one for the OpenAI-compatible endpoint (covers OpenAI and Ollama). Gemini would be a third adapter, or it can be skipped.
- Own the schema in Go. Define the `Assessment` struct and JSON schema once, in the package, and pass it to each adapter in the field that provider needs.
- Validate every response in Go after parsing, with the same rules for all providers.
- Store the model name, the provider, and a prompt version with each assessment, so results can be compared or redone.
- Keep it optional: with no provider configured, the app works without assessment.

Local model risk: small local models follow schemas less well and give lower quality judgments. The Ollama docs themselves tell you to validate the parsed response. Test the chosen local model on real jobs before you trust it.

## 5. Failure modes to design around

From the provider docs read (queried unless marked):

1. **Refusal.** OpenAI returns a `refusal` field that may not match the schema. Check for it before you parse. (OpenAI structured-outputs guide.) Anthropic's refusal behaviour is in a part of its page that was not read. Treat a stop reason other than normal end as an error until checked.
2. **Truncation.** A response that hits the output token limit is cut off. OpenAI reports an incomplete status with reason `max_output_tokens`. Treat it as an error, not as partial data. Set the output limit with room for the schema. Models that think need more room.
3. **Schema-valid but wrong.** Gemini states this directly: output can be valid JSON and still be semantically wrong, and unenforced constraints must be checked client-side. Validate ranges, enums, and non-empty reasons in Go.
4. **First-request latency.** Anthropic compiles the grammar on the first use of a schema and caches it for 24 hours. OpenAI also notes extra latency on the first request with a new schema. Expect a slower first call after each schema change.
5. **Schema rejection.** Gemini returns `400 INVALID_ARGUMENT` for schemas that are too large or deep. Anthropic rejects unsupported keywords such as recursive schemas. Keep the schema flat and small.
6. **Batch expiry.** Anthropic batches expire after 24 hours, and some requests may expire under high demand. Track per-job status and retry expired or errored jobs.
7. **Rate limits and outages.** Not read in detail. Use retries with backoff and make each assessment resumable per job (skip jobs that already have an assessment for the same model and prompt version).
8. **Cost drift.** Prices and token counts change by model (Anthropic: about 30% more tokens on 4.7 and later). Log token usage per call and set a spend limit in the provider console.
9. **Data sent to a third party.** Job text and the profile go to the provider. Gemini marks free-tier content as used to improve Google products (queried, pricing page). Use a paid tier or a local model if the profile is private. Anthropic states that batch is not eligible for Zero Data Retention (29-day retention), from the batch-processing page front matter.
10. **Prompt injection from job text.** Job postings are untrusted text. This risk was not researched in a primary source here. Our recommendation: keep the assessment output inert (a score and reasons only), never let it trigger actions, and render it as plain text.
11. **Provider differences in the OpenAI-compatible path.** Ollama lists unsupported fields (for example `tool_choice`, logprobs). Do not rely on them.

## Not verified

- OpenAI's list of supported schema keywords (cut off in the fetched page).
- Anthropic's refusal and `max_tokens` sections of the structured-outputs page (cut off).
- OpenAI and Gemini batch API limits and time windows.
- Rate limits for any provider.
- Real token counts for jobs in this project, and assessment quality per model.
- The pages were read through a page-to-text tool. Confirm any figure you rely on at the source page before you commit to a model.

## Sources

- https://platform.claude.com/docs/en/about-claude/pricing
- https://platform.claude.com/docs/en/build-with-claude/structured-outputs
- https://platform.claude.com/docs/en/build-with-claude/batch-processing
- https://developers.openai.com/api/docs/pricing
- https://developers.openai.com/api/docs/guides/structured-outputs
- https://aistudio.google.com/docs/pricing
- https://aistudio.google.com/docs/structured-output
- https://docs.ollama.com/capabilities/structured-outputs
- https://docs.ollama.com/api/openai-compatibility
