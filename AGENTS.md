<!-- fallow:agent-install v1 authored sha256=e1aaf2606e379af95d324d561c4e8fa3172c7aeceb8629d84985ea3aed3cf4b5 -->
# AGENTS.md

This file gives coding agents project-specific context. Keep it short and update it when workflows change.

## Project Overview

- A job hunting service: a Go backend and a React frontend. Protocol Buffers with Connect define the calls between them.
- Entry points: `backend/cmd/server/main.go` and `frontend/src/main.tsx`.
- Important directories:
  - `proto/`: the contract between the backend and the frontend.
  - `backend/internal/<module>/`: one Go module of behaviour in each directory.
  - `frontend/src/`: the single-page application.

## Architecture Notes

- There is one `go.mod`. A "module" in the design sense is a Go package with a small interface.
- `backend/cmd/server` only connects modules. Put behaviour in `backend/internal/`.
- `backend/internal/store` is the only package that knows about SQLite.
- Add an interface in front of a module only when a second adapter exists.
- Test a module through its interface.
- Generated code: `backend/gen/` and `frontend/src/gen/`. It is in Git. Change the `.proto` or `.sql` source, then run `just gen`.

## Commands

- Install: `just setup`
- Run: `just dev`
- Build: `just build`
- Test: `just test`
- Typecheck: `just test` includes `//frontend:typecheck`
- Lint and format: `just lint`, `just fmt`
- Regenerate code and BUILD files: `just gen`
- All CI checks: `just check` (needs a clean Git tree)

## Fallow

- Use `fallow audit --format json --quiet` before committing AI-generated changes.
- Use `fallow dead-code --format json --quiet`, `fallow dupes --format json --quiet`, and `fallow health --format json --quiet` for targeted checks.
- Use `fallow list --entry-points --format json --quiet` and `fallow list --boundaries --format json --quiet` to inspect project shape.

<!-- generated:task-matrix:start -->
| When the agent is about to...                                        | Run                                                                                                                                                             |
| -------------------------------------------------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| delete an "unused" export or file                                    | `fallow dead-code --trace <file>:<export>`                                                                                                                      |
| prove a TypeScript symbol's exact consumers before refactoring       | `fallow dead-code --type-aware --symbol-impact <file>:<export-or-class.method>`                                                                                 |
| find how one module reaches another                                  | `fallow trace --path <from> <to>` (Reports `reachable: false` instead of failing when no import path exists; type-only hops are reported, not skipped.)         |
| delete an "unused" dependency                                        | `fallow dead-code --trace-dependency <name>`                                                                                                                    |
| migrate a dependency                                                 | `fallow trace --dependency <name> --sites` (Counts each imported name, follows one hop through project wrappers, and counts each use that it cannot resolve.)   |
| commit or open a PR                                                  | `fallow audit --base <ref>`                                                                                                                                     |
| read a diff before approving it                                      | `fallow review --base <ref> --brief` (orientation, never gates: deterministic and always exit 0, unlike the audit row)                                          |
| prioritize refactoring                                               | `fallow health --hotspots --targets`                                                                                                                            |
| ask who owns code                                                    | `fallow health --ownership`                                                                                                                                     |
| check untested-but-reachable code                                    | `fallow health --coverage-gaps`                                                                                                                                 |
| improve or check the tests of a change                               | `fallow mutation --plan --base <ref>` (The plan runs no code. Without `--plan`, the command runs the project tests against each mutant, so ask the user first.) |
| consolidate duplication                                              | `fallow dupes --trace dup:<fingerprint>`                                                                                                                        |
| find feature flags                                                   | `fallow flags`                                                                                                                                                  |
| check which architecture rules apply to a file before changing it    | `fallow guard <files>`                                                                                                                                          |
| check import cycles, boundaries and policy rules after changing code | `fallow architecture`                                                                                                                                           |
| surface security candidates                                          | `fallow security`                                                                                                                                               |
| understand a finding                                                 | `fallow explain <issue-type>`                                                                                                                                   |
| scope a monorepo                                                     | `--workspace <glob> / --changed-workspaces <ref>` (global flags, prefix any command)                                                                            |
<!-- generated:task-matrix:end -->

## Agent Rules

- Do not edit: `backend/gen/`, `frontend/src/gen/`, lock files.
- Always ask before: you add a dependency that runs an install script (`allowBuilds`).
- Preferred style: write documentation in Simplified Technical English.
- Fallow analyzes TypeScript only. Use `just lint` and `just test` for Go.

---

<!-- fallow:setup-hooks:start -->
## Fallow checks

Use fallow for code-quality, cleanup, and setup tasks in this repository. Fallow checks the changed code before each `git commit` and `git push`. In Claude Code and Codex, a PreToolUse hook from `fallow agent install` runs this check and blocks the command when the verdict is `fail`. Other agents run the check themselves: `fallow audit --format json --quiet --explain --gate-marker agent`. If the verdict is `fail`, fix the reported findings before you try again. A JSON runtime error such as `{ "error": true, ... }` does not block.

Audit defaults to `gate=new-only`: only findings introduced by the current changeset affect the verdict. Inherited findings on touched files are reported under `attribution` and annotated with `introduced: false`, but do not block the commit. Set `[audit] gate = "all"` in `fallow.toml` to gate every finding in changed files.

For non-skill agents, treat the task map below as the local onboarding source: run the listed fallow command before destructive edits, before commits, and before pull request handoff.

## Fallow task map

| When the agent is about to...                                        | Run                                                                                                                                                             |
| -------------------------------------------------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| delete an "unused" export or file                                    | `fallow dead-code --trace <file>:<export>`                                                                                                                      |
| prove a TypeScript symbol's exact consumers before refactoring       | `fallow dead-code --type-aware --symbol-impact <file>:<export-or-class.method>`                                                                                 |
| find how one module reaches another                                  | `fallow trace --path <from> <to>` (Reports `reachable: false` instead of failing when no import path exists; type-only hops are reported, not skipped.)         |
| delete an "unused" dependency                                        | `fallow dead-code --trace-dependency <name>`                                                                                                                    |
| migrate a dependency                                                 | `fallow trace --dependency <name> --sites` (Counts each imported name, follows one hop through project wrappers, and counts each use that it cannot resolve.)   |
| commit or open a PR                                                  | `fallow audit --base <ref>`                                                                                                                                     |
| read a diff before approving it                                      | `fallow review --base <ref> --brief` (orientation, never gates: deterministic and always exit 0, unlike the audit row)                                          |
| prioritize refactoring                                               | `fallow health --hotspots --targets`                                                                                                                            |
| ask who owns code                                                    | `fallow health --ownership`                                                                                                                                     |
| check untested-but-reachable code                                    | `fallow health --coverage-gaps`                                                                                                                                 |
| improve or check the tests of a change                               | `fallow mutation --plan --base <ref>` (The plan runs no code. Without `--plan`, the command runs the project tests against each mutant, so ask the user first.) |
| consolidate duplication                                              | `fallow dupes --trace dup:<fingerprint>`                                                                                                                        |
| find feature flags                                                   | `fallow flags`                                                                                                                                                  |
| check which architecture rules apply to a file before changing it    | `fallow guard <files>`                                                                                                                                          |
| check import cycles, boundaries and policy rules after changing code | `fallow architecture`                                                                                                                                           |
| surface security candidates                                          | `fallow security`                                                                                                                                               |
| understand a finding                                                 | `fallow explain <issue-type>`                                                                                                                                   |
| scope a monorepo                                                     | `--workspace <glob> / --changed-workspaces <ref>` (global flags, prefix any command)                                                                            |
<!-- fallow:setup-hooks:end -->
