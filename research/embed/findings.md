# bge-small-en-v1.5 on the hugot pure-Go backend

## Result

**Go** with 4 or more CPU threads. The product must (1) cut text to 512 tokens and (2) use `[CLS]` pooling (`RunRaw`). hugot does neither.

| Measure | Go if | Measured (10 threads) |
| --- | --- | --- |
| Long documents, end to end | 1.4 documents/s or more (5,000 Jobs in 1 hour) | 2.0 |
| Peak RSS | 1.5 GiB or less | 1.33 GiB |
| Cold start | 10 s or less | 0.6 s |

At 2 threads the rate is 0.89 documents/s, which fails.

## Machine

Apple M4, 10 threads, 32 GiB, macOS 27.2.1, arm64. Go 1.27.4, `CGO_ENABLED=0`, hugot v0.9.0, go-huggingface v0.4.40, `NewGoSession`.

## Measured 2026-12-10

All documents were 512 tokens after the cut (slowest case).

Cold start, 5 runs, warm file cache: load 0.037-0.038 s, first embedding 0.53-0.55 s, process 0.59-0.60 s, peak RSS 519-520 MiB.

500 documents, 10 threads, 3 runs for each batch size:

| Batch | Inference documents/s | Process time | Peak RSS |
| --- | --- | --- | --- |
| 1 | 2.436-2.441 | 248 s | 1,360 MiB |
| 8 | 2.584-2.600 | 238-239 s | 2,042-2,069 MiB |

- Inference excludes the 512-token cut. The cut took 42 s for 500 documents (85 ms each).
- Use batch 1.
- `GOMEMLIMIT=800MiB` (1 run, batch 1): same speed, peak RSS 960 MiB.

Thread limit (`GOMAXPROCS`), 48 documents, batch 1, 3 runs:

| Threads | Inference documents/s | With the cut | Peak RSS |
| --- | --- | --- | --- |
| 2 | 0.964 | 0.89 | 753-754 MiB |
| 4 | 1.80-1.85 | 1.57-1.60 | 763-764 MiB |

Estimates at 10 threads: 5,000 Jobs in about 41 minutes; 300,000 Jobs in about 41 hours. A small server CPU can be much slower than an M4.

## Truncation

- The Go tokenizer ignores the maximum length for `tokenizer.json`.
- 1,202 tokens went to a model with 512 positions with no error. Such a vector is not reliable.
- The harness cuts the text at the end of token 510 (`truncate` in `main.go`).
- All 500 documents were over the limit: minimum 1,077, median 1,499, 90th percentile 1,800, maximum 2,665 tokens.
- On average 33% of the characters stay. The end of each posting is lost (usually requirements, benefits and legal text).
- The first 266 tokens are the same company text in every posting.

A test removed the 16 paragraphs that are in more than half of the postings (3,480 characters). Remove repeated company text before the cut.

| 234 real postings, cosine | Same department mean | Other mean | AUC | Nearest neighbor in same department |
| --- | --- | --- | --- | --- |
| Full text | 0.948 | 0.891 | 0.947 | 169 |
| Repeated text removed | 0.877 | 0.760 | 0.934 | 171 |

The ranking is almost the same. The scores spread more, so a threshold is easier to set.

## Sanity check

- 12 short hand-written postings in 4 role groups: same group mean 0.680 (minimum 0.637), other mean 0.484 (maximum 0.573).
- A short text in a padded batch gives the same vector as alone (cosine 1.000000).

## Data

234 real postings from one company (GitLab) from the local sample database, not in Git. 266 variants (paragraphs in a different order) make 500. Input is title, department and description.

## Model files

Source: `https://huggingface.co/BAAI/bge-small-en-v1.5/resolve/5c38ec7c405ec4b44b94cc5a9bb96e735b38267a/<file>`

| File | SHA-256 |
| --- | --- |
| `onnx/model.onnx` (133,093,490 bytes) | `828e1496d7fabb79cfa4dcd84fa38625c0d3d21da474a00f08db0f559940cf35` |
| `tokenizer.json` | `d241a60d5e8f04cc1b2b3e9ef7a4921b27bf526d9f6050ab90f9267a1f9e5c66` |
| `config.json` | `094f8e891b932f2000c92cfc663bac4c62069f5d8af5b5278c4306aef3084750` |
| `tokenizer_config.json` | `9261e7d79b44c8195c1cada2b453e55b00aeb81e907a6664974b4d7776172ab3` |
| `special_tokens_map.json` | `b6d346be366a7d1d48332dbc9fdf3bf8960b5d879522b7799ddba59e76237ee3` |
| `vocab.txt` | `07eced375cec144d27c900241f3e339478dec958f92fddbc551f295c992038a3` |
| `sentence_bert_config.json` | `84e39fda68ccbff05bfa723ae9c0e70e23e2ec373b76e0f8c6e71af72a693cbf` |
| `1_Pooling/config.json` | `d1caf60c96f5fba2157c0c26b76d80818fad6cf0b8eb5e73ec372ff9818eba5c` |

## Fallback if the target machine is too slow

1. Run this benchmark on the target machine first.
2. If it fails, use `onnxruntime_go` with the same model (needs cgo and a shared library).
3. If cgo is not acceptable, use an API embedder, for example `text-embedding-3-small`. Job text then leaves the machine, and offline use stops.

## Not measured

Linux, amd64 or a small server CPU (the amd64 build compiles); equality with `sentence-transformers` vectors; short documents; a cold file cache; the fallbacks.

## Run again

```sh
CGO_ENABLED=0 go build -o /tmp/embedbench .
/usr/bin/time -l /tmp/embedbench -model <dir> -data <jsonl of title, department, description> -mode bench -n 500 -batch 1
```

Other modes: `cold`, `tokens`, `sanity`, `notrunc`.
