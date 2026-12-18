bazel := "bazelisk"
pnpm_biome := "pnpm exec biome"

default:
    @just --list

# Install pinned tools and frontend dependencies
setup:
    mise install
    pnpm install --frozen-lockfile

# Run the backend and the Vite dev server together; Ctrl-C stops both
dev:
    #!/usr/bin/env bash
    set -euo pipefail
    trap 'kill 0' EXIT
    just backend &
    just frontend &
    wait

# Run the personal instance from .data/personal (port 8080)
personal:
    "{{justfile_directory()}}/.data/personal/run.sh"

backend:
    {{bazel}} run //backend/cmd/server -- -db "{{justfile_directory()}}/.data/rexxar.db"

frontend:
    pnpm --filter frontend dev

build:
    {{bazel}} build //...

test:
    {{bazel}} test //...

lint:
    golangci-lint run ./...
    buf lint
    {{pnpm_biome}} check .
    buildifier -mode=check -lint=warn -r .

fmt:
    golangci-lint fmt ./...
    buf format -w
    {{pnpm_biome}} check --write .
    buildifier -r .

# Regenerate checked-in code, BUILD files and Bazel's dependency list
gen:
    buf generate
    sqlc generate
    {{bazel}} run //:gazelle
    {{bazel}} mod tidy

# Fail if `just gen` changes anything
gen-check: gen
    git diff --exit-code
    @test -z "$(git ls-files --others --exclude-standard)" || { git ls-files --others --exclude-standard; exit 1; }

# Everything CI runs. Generation writes files, so it finishes first.
check: gen-check verify

# `bazel test` also builds every target, so `build` is not necessary here
[private]
[parallel]
verify: lint test
