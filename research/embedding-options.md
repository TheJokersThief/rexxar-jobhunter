# Embedding options for job-description similarity

Issue: #12. Research date: 2026-12-09. All facts come from first-party pages (vendor docs, model cards, project READMEs). Each fact has a source link and a read date. Items marked "Estimated" are my own calculations. Items marked "Not found" were not on the primary page.

## Short answer

- For a few hundred thousand descriptions, API cost is small. Estimated: under USD 30 for any option below, and about USD 3 or less for the cheapest ones.
- Quality differences between the small models are small on the MTEB benchmark (about 62 average for the small models listed here). Test on real job data before you choose.
- Local is practical in Go. The lowest-risk path is a small ONNX model (384 dimensions) run in-process with `hugot` (pure Go, no cgo) or `onnxruntime_go` (cgo plus a shared library).
- `sqlite-vec` is the main SQLite vector option. It is pre-v1. The README does not state how it searches, so measure it at 300k rows before you commit.

## Assumptions (Estimated)

- 300,000 descriptions. One user, one SQLite file.
- 500 tokens per description on average. This is a guess, not measured. Measure it on real data with the model's tokenizer.
- Total input: 300,000 x 500 = 150M tokens.
- Cost = price per 1M tokens x 150.

## API options

| Model | Dimensions | Max input | Price per 1M tokens | Estimated cost, 150M tokens | Source |
|---|---|---|---|---|---|
| OpenAI `text-embedding-3-small` | 1536 | 8192 tokens | USD 0.02 | USD 3.00 | [OpenAI pricing](https://developers.openai.com/api/docs/pricing), [OpenAI embeddings guide](https://developers.openai.com/api/docs/guides/embeddings), read 2026-12-09 |
| OpenAI `text-embedding-3-large` | 3072 | 8192 tokens | USD 0.13 | USD 19.50 | same |
| Google `gemini-embedding-001` (text) | Not found | Not found | USD 0.15 standard, USD 0.075 batch | USD 22.50 standard, USD 11.25 batch | [Gemini API pricing](https://aistudio.google.com/docs/pricing), read 2026-12-09 |
| Google `gemini-embedding-2` (multimodal) | Not found | Not found | USD 0.20 standard, USD 0.10 batch (text) | USD 30.00 standard, USD 15.00 batch | same |
| Voyage `voyage-4-lite` | 1024 default (256, 512, 2048 allowed) | 32,000 tokens | USD 0.02 | USD 3.00 before free tokens | [Voyage pricing](https://docs.voyageai.com/docs/pricing), [Voyage models](https://docs.voyageai.com/docs/embeddings), read 2026-12-09 |
| Voyage `voyage-4` | same | 32,000 tokens | USD 0.06 | USD 9.00 before free tokens | same |
| Voyage `voyage-4-large` | same | 32,000 tokens | USD 0.12 | USD 18.00 before free tokens | same |

Notes:

- OpenAI MTEB scores on the embeddings guide: `3-small` 62.3%, `3-large` 64.6%, `ada-002` 61.0% (read 2026-12-09). The `dimensions` parameter shortens the output vectors.
- The OpenAI pricing page shows no batch price for embeddings (read 2026-12-09).
- Voyage gives 200M free tokens for the 4-series models. The free tokens do not apply to batch use. The batch discount is 33% (Voyage pricing, read 2026-12-09). Estimated: the whole 150M-token corpus fits inside the free tokens on the standard endpoint. Check the terms and the rate limits before you rely on this.
- Voyage gives no benchmark numbers on the models page. It only gives vendor claims (read 2026-12-09). Voyage also lists an open-weight `voyage-4-nano` on Hugging Face. I did not read its model card.
- The Gemini free tier exists for embeddings (standard only). On the free tier, content may be used to improve Google products (Gemini API pricing, read 2026-12-09). Check this if you embed private notes.
- Ongoing cost is small. Only new descriptions need new embeddings.

## Local options

| Model | Dimensions | Max input | License | Size | Quality figure | Source |
|---|---|---|---|---|---|---|
| `BAAI/bge-small-en-v1.5` | 384 | 512 tokens | MIT | 33.4M parameters | MTEB average 62.17 (56 datasets) | [model card](https://huggingface.co/BAAI/bge-small-en-v1.5), read 2026-12-09 |
| `sentence-transformers/all-MiniLM-L6-v2` | 384 | 256 word pieces by default (trained at 128) | Apache-2.0 | 22.7M parameters | Not found | [model card](https://huggingface.co/sentence-transformers/all-MiniLM-L6-v2), read 2026-12-09 |
| `nomic-ai/nomic-embed-text-v1.5` | 768 (Matryoshka: 512, 256, 128, 64) | 8192 tokens | Apache-2.0 | Not found | MTEB 62.28 at 768, 61.04 at 256, 56.10 at 64 | [model card](https://huggingface.co/nomic-ai/nomic-embed-text-v1.5), read 2026-12-09 |

Notes:

- All three list ONNX support on the model card.
- Nomic needs a task prefix on each input. Use `search_document` for stored text and `search_query` for queries. A missing prefix is an easy mistake.
- all-MiniLM-L6-v2 cuts input at 256 word pieces. Many job descriptions are longer. Chunk them or pick a model with a longer limit.
- Local cost is CPU time only. I found no primary throughput figure. Measure it on the target machine.

## Running a local model from Go

| Option | cgo | Notes | Source |
|---|---|---|---|
| `hugot` pure-Go backend | No | Runs ONNX transformer pipelines, including feature extraction (embeddings). The README says the pure-Go backend suits small models such as all-MiniLM-L6-v2 and works best with batches of about 32. `GOEXPERIMENT=simd` speeds it up a lot. For higher performance, the README recommends the ORT or XLA backends. Apache-2.0. | [hugot README](https://github.com/knights-analytics/hugot), read 2026-12-09 |
| `hugot` ORT backend | Yes | Build tag `ORT`. Needs the ONNX Runtime shared library. | same |
| `onnxruntime_go` | Yes | You must supply the matching ONNX Runtime shared library and set its path. The wrapper uses C API 1.31.0 headers, so it likely needs that exact library version. macOS, Linux, Windows. MIT. | [onnxruntime_go README](https://github.com/yalue/onnxruntime_go), read 2026-12-09 |
| Ollama sidecar | No (HTTP) | `ollama pull nomic-embed-text`, then POST `/api/embed` on `localhost:11434`. Model size 274MB. The Ollama page gives a 2K context window, lower than the 8192 on the Hugging Face card. The Ollama page states no license. | [Ollama library page](https://ollama.com/library/nomic-embed-text), read 2026-12-09 |

Trade-off: an in-process model keeps the service as one binary and adds no network call. A sidecar keeps cgo and model files out of the Go build but adds a process to run.

## Vector search in SQLite

### sqlite-vec

Sources: [sqlite-vec README](https://github.com/asg017/sqlite-vec), [releases](https://github.com/asg017/sqlite-vec/releases), [vec0 docs](https://alexgarcia.xyz/sqlite-vec/features/vec0.html), read 2026-12-09.

- Pre-v1. The README says: "expect breaking changes".
- Latest release: v0.1.9 (31 March, per the releases page). Newest pre-release: v0.1.10-alpha.4 (18 May). It adds ANN indexes: rescore, IVF (experimental, not enabled) and DiskANN. The release notes say DiskANN deletes are "quite expensive".
- It stores and queries float, int8 and binary vectors in `vec0` virtual tables. The README gives no detail on quantization trade-offs.
- Query form: `MATCH` with `ORDER BY distance LIMIT`.
- Limits from the vec0 docs: 4 partition key columns, 16 metadata columns, 16 auxiliary columns. Rule of thumb: about 100s of vectors per partition key value.
- Dual license: Apache-2.0 and MIT.
- Go: `go get github.com/asg017/sqlite-vec/bindings/go`. The repo also has a `bindings/go/ncruces` folder with a patch file (`go-sqlite3.patch`) for the ncruces SQLite driver. I could not read how either binding works from the pages fetched. Not found: which driver the main binding needs, and whether it fits the driver the backend uses now. Check `backend/internal/store` before you decide.
- Not found: the README and vec0 docs do not say if the plain search is brute force, and give no benchmark or dataset-size limit. The only performance claim is "fast enough". Test at 300k rows with your dimension.

### Storage size (Estimated)

Formula: 300,000 x dimensions x bytes per value.

| Dimensions | float32 | int8 |
|---|---|---|
| 384 | 460.8 MB | 115.2 MB |
| 768 | 921.6 MB | 230.4 MB |
| 1536 | 1.84 GB | 460.8 MB |

Small dimensions reduce disk use and scan time. Nomic Matryoshka at 256 (MTEB 61.04) is a compact choice. The OpenAI `dimensions` parameter and the Voyage 256-dimension output are the API equivalents.

### Alternatives

- Keep vectors as BLOBs in a normal table and compute cosine similarity in Go. At 300k x 384 float32 (about 461 MB), one query reads all vectors. This needs no extension and no cgo. I did not measure it. Measure it before you pick sqlite-vec.
- I did not research other SQLite vector extensions or a separate vector database in this pass.

## Open questions

1. Real average token count per description. This sets the API cost.
2. Which SQLite driver does the backend use? This decides which sqlite-vec binding fits, and whether cgo is acceptable. `AGENTS.md` says `backend/internal/store` is the only package that touches SQLite.
3. Query latency of sqlite-vec and of a Go scan at 300k rows, on the target machine.
4. Quality on real data. MTEB averages do not measure job-description similarity. Build a small labelled set (for example 50 pairs) and compare two or three models.

## Suggested next step

Prototype with `bge-small-en-v1.5` (384 dimensions) through `hugot` pure Go, and with OpenAI `text-embedding-3-small` as the API baseline (about USD 3, Estimated). Compare on a labelled sample. Store vectors as BLOBs first, then try sqlite-vec if the Go scan is too slow.
