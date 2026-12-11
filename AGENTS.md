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

## Commits and Pull Requests

- Write each commit message and each pull request title as a [Conventional Commit](https://www.conventionalcommits.org/): `<type>(<optional scope>): <description>`.
- Use `feat` for a new function and `fix` for a bug fix. Other types are `build`, `chore`, `ci`, `docs`, `perf`, `refactor`, `revert`, `style` and `test`.
- For a breaking change, put `!` before the colon.
- A pull request title must be a Conventional Commit. The `PR title` check in CI fails if it is not.
- Squash a pull request when you merge it. release-please makes the release notes from the titles on `main`.
- A pull request that changes the frontend must show before and after screenshots in its body. Take "before" from `main` and "after" from the branch, with the same data and window size. Include a phone width if the phone view changes.
- Keep screenshots out of the code branches. Push them to the `pr-screenshots` branch, in `pr-<number>/`, and link the `raw.githubusercontent.com` URLs.
- The repository is public. Use test data only: no real Goals, access token or personal data in a screenshot.

## Agent Rules

- Do not edit: `backend/gen/`, `frontend/src/gen/`, lock files.
- Always ask before: you add a dependency that runs an install script (`allowBuilds`).
- Preferred style: write documentation in Simplified Technical English.
- A change to a setting, a job board or a feature updates its page in `docs/` in the same pull request.
- Fallow analyzes TypeScript only. `.fallowrc.json` configures it. Use `just lint` and `just test` for Go.
