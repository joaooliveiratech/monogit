# AGENTS.md

This file provides guidance to coding agents when working with code in this repository.

MonoGit is a multi-repo Git dashboard TUI. It scans a root directory for Git repositories and shows branches, ahead/behind counts, and dirty state, with one-key Git actions behind confirmation modals.

Read [`RULES.md`](./RULES.md) before making changes. When this repo sits inside the `~/dev` workspace, the parent `AGENTS.md` and `RULES.md` also apply.

## Commands

```bash
go build -o monogit ./cmd/monogit    # no Makefile
go install ./cmd/monogit             # make the updated TUI available on PATH
go test ./...
go test -race -count=1 ./...
go vet ./...
golangci-lint run ./...              # .golangci.yml present
go test ./internal/adapters/tui -run TestName    # single test
```

Runtime flags: `-path` (scan root, default `.`), `-interval` (auto-fetch interval, default `5m`), `-version`.

## Architecture

`adapters → usecase → domain`, dependencies inward only.

- `internal/domain/git.go` — entities (`Repository`, `RepositorySnapshot`, `BranchInfo`, `FileStatus`) plus the narrow ports: `BranchManager`, `StatusReporter`, `LogProvider`, `HealthChecker`, `RemoteOperator`, `CommitManager`, `StashManager`, `FileDiscarder`, `TagManager`, `MergeOperator`, `ConflictResolver`, `RebaseOperator`, composed into `GitProvider` and `RepositoryOperator`.
- `internal/adapters/git/git_adapter.go` — the only place that shells out to `git`, via `exec.Command` with discrete args. `SetConcurrency` bounds parallel repo work.
- `internal/usecase/git_usecase.go` — thin orchestration over the ports. New TUI features go through here, never straight to the adapter.
- `internal/adapters/tui/` — Bubble Tea layer, split by responsibility: `model.go` (struct + layout constants), `messages.go` (msg types), `commands.go` (all IO as `tea.Cmd`), `update.go` (single type switch dispatching to `update_git.go`, `update_keys*.go`), `view*.go`, `config_panel.go`, `rebase_panel.go`, `splash.go`, `palette.go` (the `:` command palette), `pending_keys.go` (counts and key sequences), `motions.go` (jump list, attention motions, dot-repeat), `which_key.go`.
- `internal/pkg/` — `config/` (JSON at `~/.config/monogit/config.json`, forced to `0600`, plus `startup_cache.go`), `scanner/` (repo discovery), `editor/` (editor detection), `logging/`, `ui/` (styles + themes).
- `internal/testutil/` — shared test helpers.

Adding a Git operation: extend the relevant port in `domain`, implement it in `adapters/git`, expose it on `GitUseCase`, then wire a `tea.Cmd` in `tui/commands.go` and a message handler in `tui/update_git.go`.

## UI state

Two values describe what the interface is showing; neither is duplicated in
booleans:

- `Model.detailView` — what the right-hand panel shows (`DetailLog`,
  `DetailFiles`, `DetailBranches`, `DetailStashes`, `DetailConflicts`,
  `DetailRebase`). Switch it with `setDetailView`, which clears the state owned
  by the view being left.
- `Model.overlays` — the stack of layers drawn over the dashboard, innermost
  last. `routeKey` dispatches keys to the top of the stack and `renderOverlay`
  draws it; `Esc` pops one layer. Overlays that render inside the dashboard
  rather than replacing the frame return false from `Overlay.replacesFrame`.

Rendering is deferred: `refreshViewports` only marks the panels stale, and
`View` resolves them once per frame through `syncViewports`. Handlers may call
it freely without paying for a render per message.

Lip Gloss v2 counts the border and padding inside `Width` and `Height`, so
those are outer dimensions. `TestLipglossCardWidth` pins this rule.

## Conventions

- `Update` never performs IO. It mutates model state and returns commands.
- Every mutating Git action (push, reset, discard, tag delete, interactive rebase) requires a confirmation modal first. Fetch is the one documented exception.
- The version string lives in **two** places and both must be bumped: `cmd/monogit/main.go` (`version`, overridden by goreleaser ldflags) and `internal/adapters/tui/model.go` (`var Version`, the dev-build footer fallback). Also update the README tag and Homebrew badges.
- Config defaults live in `internal/pkg/config/config.go` and are re-validated on load — out-of-range values silently fall back to defaults.
- Release: push a `v*` tag; `.github/workflows/goreleaser.yml` runs `goreleaser release --clean` and updates the `joaooliveiratech/homebrew-tap` cask.
