# Contributing

The backend is in Go. The frontend is in TypeScript with React.

## Set up

1. Install [mise](https://mise.jdx.dev/getting-started.html).
2. Run `mise trust`, then `mise install`.
3. Run `just setup`.

`mise.toml` pins the versions of all tools.

## Commands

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

The Bazel build makes the fast embedding code. A `go build` binary embeds approximately 15 times slower, unless you set `GOEXPERIMENT=simd`.

## Layout

| Path                  | Contents                                                               |
| --------------------- | ---------------------------------------------------------------------- |
| `proto/`              | The contract between the backend and the frontend.                     |
| `backend/cmd/server/` | The server program. It only connects modules.                          |
| `backend/internal/`   | The Go modules. Each one hides its behaviour behind a small interface. |
| `backend/gen/`        | Generated Go code. Do not edit it.                                     |
| `frontend/`           | The single-page application.                                           |
| `docs/`               | The documentation for users.                                           |
| `install.sh`          | The installer. Each release contains it.                               |

[`GLOSSARY.md`](GLOSSARY.md) gives the terms of the project.

## Add a Go module

1. Make the directory `backend/internal/<name>/`.
2. Write the code and the tests.
3. Run `just gen`. This writes the BUILD file.

## Change the contract

1. Edit the files in `proto/`.
2. Run `just gen`.
3. Update the backend and the frontend.

## Documentation

Write in Simplified Technical English. A change to a setting, a job board or a feature updates its page in `docs/` in the same pull request.

To test a change to `install.sh`, use a temporary home directory and select a release:

```sh
HOME=$(mktemp -d) REXXAR_RELEASE_URL=https://github.com/TheJokersThief/rexxar-jobhunter/releases/download/v<version> sh install.sh
shellcheck install.sh
```

## Releases

All parts of the repository have one version.

1. Write each pull request title as a [Conventional Commit](https://www.conventionalcommits.org/). CI checks the title. Squash the pull request when you merge it.
2. [release-please](https://github.com/googleapis/release-please) opens a release pull request. It contains the new version and the release notes.
3. Merge the release pull request. This makes the Git tag and the GitHub release. The same workflow then publishes the container image, the binaries, `install.sh` and the `rexxar-setup` skill.

Do not edit `CHANGELOG.md`, `version.txt` or `.release-please-manifest.json` by hand.

CI does not start on the release pull request, because GitHub does not start workflows for pull requests that `GITHUB_TOKEN` opens. To start CI, close and open the pull request.

## Coding agents

`AGENTS.md` gives instructions to coding agents. `CLAUDE.md` imports it.

[Fallow](https://fallow.tools/docs/) examines the TypeScript code. It does not examine the Go code. `.fallowrc.json` contains the configuration for this repository. Install fallow and its agent tools on your computer, not in this repository.
