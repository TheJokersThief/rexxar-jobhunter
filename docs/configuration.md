# Configuration

## Steps

### Change a setting

1. Stop the server.
2. Start it with a flag or an environment variable:

```sh
rexxar-server -poll-interval 12h
REXXAR_POLL_INTERVAL=12h rexxar-server
```

With the installer, add `-db ~/.local/share/rexxar/rexxar.db` each time, or the server uses `rexxar.db` in the current directory. With Docker Compose, add the variable under `environment`.

### Turn on embeddings

Embeddings compare Jobs by their text. They add "Similar Jobs" on a Job, the "similar to shortlisted" [Rule](rules.md#similar-to-shortlisted), and the Clusters screen. They are off by default.

```sh
rexxar-server -embeddings
REXXAR_EMBEDDINGS=true rexxar-server
```

With Docker Compose, add `REXXAR_EMBEDDINGS: "true"` under `environment`.

The first start downloads the model `bge-small-en-v1.5` (about 135 MB) from Hugging Face and checks each file against a fixed checksum. After that, the model runs on your computer, and no Job text leaves it. If the download fails, the server continues to run and tries again later.

## Reference

### Settings

Set these with a flag or an environment variable. A variable overrides its flag. An empty variable has no effect.

| Flag                  | Variable                    | Default          | Contents                                                                         |
| --------------------- | --------------------------- | ---------------- | -------------------------------------------------------------------------------- |
| `-addr`               | `REXXAR_ADDR`               | `127.0.0.1:8080` | The address to listen on. See [phone access](operations.md#use-it-from-a-phone). |
| `-db`                 | `REXXAR_DB`                 | `rexxar.db`      | The path of the SQLite database.                                                 |
| `-backup-dir`         | `REXXAR_BACKUP_DIR`         |                  | The directory of the backups. Default: `backups` next to `-db`.                  |
| `-backup-keep`        | `REXXAR_BACKUP_KEEP`        | `7`              | The number of backups of each kind to keep. The minimum is 1.                    |
| `-per-host-limit`     | `REXXAR_PER_HOST_LIMIT`     | `1`              | The number of requests to one host at the same time, from 1 to 32.               |
| `-poll-interval`      | `REXXAR_POLL_INTERVAL`      | `6h`             | The poll interval of a Company that has none. The minimum is `1m`.               |
| `-seed-companies`     | `REXXAR_SEED_COMPANIES`     | `true`           | Adds the [starting Companies](job-boards.md#starting-companies).                 |
| `-embeddings`         | `REXXAR_EMBEDDINGS`         | `false`          | Enables [embeddings](#turn-on-embeddings).                                       |
| `-model-path`         | `REXXAR_MODEL_PATH`         |                  | The directory of the embedding model.                                            |
| `-cluster-similarity` | `REXXAR_CLUSTER_SIMILARITY` | `0.8`            | The mean similarity that joins Jobs into a cluster, up to 1. Needs embeddings.   |
| `-cluster-min-size`   | `REXXAR_CLUSTER_MIN_SIZE`   | `3`              | The smallest number of Jobs in a cluster, from 2. Needs embeddings.              |
| `-llm-provider`       | `REXXAR_LLM_PROVIDER`       |                  | `anthropic`, `openai` or `claude-cli`. See [Assessment](assessment.md).          |
| `-llm-model`          | `REXXAR_LLM_MODEL`          |                  | The model of the provider.                                                       |
| `-llm-base-url`       | `REXXAR_LLM_BASE_URL`       |                  | The base URL of the LLM API. Necessary for `openai`.                             |
| `-llm-run-cap`        | `REXXAR_LLM_RUN_CAP`        | `20`             | The largest number of Jobs that one run can have waiting, from 1 to 500.         |
| `-mcp`                | `REXXAR_MCP`                | `false`          | Enables the [MCP endpoint](operations.md#connect-an-ai-client-mcp).              |
| `-telemetry`          | `REXXAR_TELEMETRY`          | `false`          | Enables [OpenTelemetry and the Telemetry view](telemetry.md).                    |

Write a boolean flag as `-embeddings` or `-embeddings=false`.

### Secrets

Secrets have no flag. Set the variable, or set the variable with `_FILE` added to the path of a file that contains the secret. Do not set the two together. An empty secret is an error.

| Variable              | Contents                 |
| --------------------- | ------------------------ |
| `REXXAR_ACCESS_TOKEN` | The shared access token. |
| `REXXAR_LLM_API_KEY`  | The key of the LLM API.  |

## How it works

The server reads its settings only when it starts. It stops with a message if a value is not correct.

### Embeddings

The model directory is `models/bge-small-en-v1.5` next to the database. Set `-model-path` to use a different directory. A model directory alone does not turn embeddings on.

If you turn embeddings off again, the vectors stay in the database. A saved "similar to shortlisted" Rule stays, and every Job is unknown to it.

The Clusters screen groups similar Jobs of the default Rule Set's result, at most 5,000 of them. The server computes the groups again each day and when that Rule Set changes, after the waiting Jobs are embedded. Each group shows the words that set it apart, and the number of its Jobs that you marked as applied. The groups with the most applied Jobs come first.

The server embeds the Jobs in the background. It needs approximately 1 GB of memory. One embedding uses at most 3 processor cores. On an Apple M4 it embeds approximately 9 Jobs each second and uses approximately 2 cores.
