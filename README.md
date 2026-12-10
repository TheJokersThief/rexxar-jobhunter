# rexxar-jobhunter

A job hunting service. The backend is in Go. The frontend is in TypeScript with React.

## Set up

1. Install [mise](https://mise.jdx.dev/getting-started.html).
2. Run `mise trust`, then `mise install`.
3. Run `just setup`.

`mise.toml` pins the versions of all tools.

## Use

| Command      | Result                                                         |
| ------------ | -------------------------------------------------------------- |
| `just dev`   | Starts the backend on port 8080 and the frontend on port 5173. |
| `just build` | Builds all targets with Bazel.                                 |
| `just test`  | Runs all tests with Bazel, and the TypeScript type check.      |
| `just lint`  | Runs the linters.                                              |
| `just fmt`   | Formats the code.                                              |
| `just gen`   | Regenerates code and BUILD files.                              |
| `just check` | Runs all CI checks. Commit your changes first.                 |

The server program also serves the web UI. After `just build`, run `bazel-bin/backend/cmd/server/server_/server` and open <http://127.0.0.1:8080>. Only a Bazel build contains the web UI. A `go build` binary shows a placeholder page.

## Settings

Set these with a flag or an environment variable. A variable overrides its flag. An empty variable has no effect.

| Flag              | Variable                | Default          | Contents                                                           |
| ----------------- | ----------------------- | ---------------- | ------------------------------------------------------------------ |
| `-addr`           | `REXXAR_ADDR`           | `127.0.0.1:8080` | The address to listen on.                                          |
| `-db`             | `REXXAR_DB`             | `rexxar.db`      | The path of the SQLite database.                                   |
| `-per-host-limit` | `REXXAR_PER_HOST_LIMIT` | `1`              | The number of requests to one host at the same time, from 1 to 32. |
| `-poll-interval`  | `REXXAR_POLL_INTERVAL`  | `6h`             | The poll interval of a Company that has none. The minimum is `1m`. |
| `-embeddings`     | `REXXAR_EMBEDDINGS`     | `false`          | Enables embeddings. Not used yet.                                  |
| `-model-path`     | `REXXAR_MODEL_PATH`     |                  | The path of the embedding model file. Not used yet.                |
| `-llm-provider`   | `REXXAR_LLM_PROVIDER`   |                  | The LLM provider. Not used yet.                                    |
| `-llm-model`      | `REXXAR_LLM_MODEL`      |                  | The LLM model. Needs a provider. Not used yet.                     |
| `-llm-base-url`   | `REXXAR_LLM_BASE_URL`   |                  | The base URL of the LLM API. Needs a provider. Not used yet.       |

Write a boolean flag as `-embeddings` or `-embeddings=false`.

### Secrets

Secrets have no flag. Set the variable, or set the variable with `_FILE` added to the path of a file that contains the secret. Do not set the two together. An empty secret is an error.

| Variable              | Contents                              |
| --------------------- | ------------------------------------- |
| `REXXAR_ACCESS_TOKEN` | The shared access token.              |
| `REXXAR_LLM_API_KEY`  | The key of the LLM API. Not used yet. |

## Access

By default, the server listens on loopback only. To listen on a different address, set `-addr`, for example `-addr 0.0.0.0:8080`.

If you set an access token, every call to the API must send it. The web UI asks for the token and keeps it in the browser. Use printable ASCII characters without spaces, for example the output of `openssl rand -hex 32`.

If you do not set a token, the server trusts the network. Everyone who can reach the address can read and change all data. The server writes a warning at startup.

The server does not use TLS. On a network that you do not trust, put a TLS proxy in front of it.

## Layout

| Path                  | Contents                                                               |
| --------------------- | ---------------------------------------------------------------------- |
| `proto/`              | The contract between the backend and the frontend.                     |
| `backend/cmd/server/` | The server program. It only connects modules.                          |
| `backend/internal/`   | The Go modules. Each one hides its behaviour behind a small interface. |
| `backend/gen/`        | Generated Go code. Do not edit it.                                     |
| `frontend/`           | The single-page application.                                           |

## Add a Go module

1. Make the directory `backend/internal/<name>/`.
2. Write the code and the tests.
3. Run `just gen`. This writes the BUILD file.

## Change the contract

1. Edit the files in `proto/`.
2. Run `just gen`.
3. Update the backend and the frontend.

## Releases

All parts of the repository have one version.

1. Write each pull request title as a [Conventional Commit](https://www.conventionalcommits.org/). CI checks the title. Squash the pull request when you merge it.
2. [release-please](https://github.com/googleapis/release-please) opens a release pull request. It contains the new version and the release notes.
3. Merge the release pull request. This makes the Git tag and the GitHub release.

Do not edit `CHANGELOG.md`, `version.txt` or `.release-please-manifest.json` by hand.

CI does not start on the release pull request, because GitHub does not start workflows for pull requests that `GITHUB_TOKEN` opens. To start CI, close and open the pull request.

## Coding agents

`AGENTS.md` gives instructions to coding agents. `CLAUDE.md` imports it.

[Fallow](https://fallow.tools/docs/) examines the TypeScript code. It does not examine the Go code. `.fallowrc.json` contains the configuration for this repository. Install fallow and its agent tools on your computer, not in this repository.
