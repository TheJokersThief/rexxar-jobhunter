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

## Coding agents

[Fallow](https://fallow.tools/docs/) examines the TypeScript code. It does not examine the Go code.

The repository contains this setup for Claude Code:

| File                           | Purpose                                                                                                  |
| ------------------------------ | -------------------------------------------------------------------------------------------------------- |
| `AGENTS.md`                    | Instructions for agents. `CLAUDE.md` imports this file.                                                  |
| `.claude/skills/`              | The fallow skills.                                                                                       |
| `.mcp.json`                    | The fallow MCP server. Claude Code asks you for approval before it starts the server.                    |
| `.claude/hooks/fallow-gate.sh` | Examines changes before `git commit` and `git push`. It stops the command if fallow finds a new problem. |
| `.fallowrc.json`               | The fallow configuration.                                                                                |

To examine the state of the setup, run `fallow agent status`. After you change the fallow version in `mise.toml`, run `fallow agent install --harness claude`.
