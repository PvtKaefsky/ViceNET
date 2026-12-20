# ViceNET fork

`PvtKaefsky/ViceNET` is a personal fork of [trevaun23/ViceNET](https://github.com/trevaun23/ViceNET), an unofficial GTA VI mod that gives story-mode NPCs LLM-driven dialogue, memory, voices and actions. The mod itself is described in upstream's [README.md](../README.md). The fork adds its own changes while staying mergeable with every upstream release.

## How the fork relates to upstream

- Fork builds keep upstream's version string. The fork publishes no releases.
- Fork changes live in fork-owned files, which do not exist on `upstream/main`. An upstream-owned file changes only where no seam can do the job, and the table below lists each one.
- A fix that helps every ViceNET user lands in the fork first and is offered upstream by the user.
- The rules for coding sessions are in [CLAUDE.md](../CLAUDE.md).

## How it works

The in-game plugin `ViceNet.asi` talks to the companion `ViceNet.exe` over the named pipe `\\.\pipe\ViceNet`. The companion calls the LLM, TTS and STT providers the user configures, and serves the dashboard and HTTP API on `127.0.0.1`. The fork's dashboard guard refuses a foreign `Host` and cross-origin writes before a request reaches the dashboard. [architecture.md](architecture.md) has the details.

## Structure

| Path | Owner | Contents |
| --- | --- | --- |
| `plugin/` | upstream | The in-game plugin, C++ cross-compiled with `clang++` and `lld-link` |
| `companion/` | upstream, and the fork's `fork_*.go` files | The Go companion, its dashboard and its tests |
| `companion/fork_webguard.go` | fork | The dashboard guard |
| `gamedata/`, `package/` | upstream | Game data tables and the release's installers, licences and voices |
| `tests/` | upstream | The end-to-end test `tests/integration.py` |
| `tools/` | upstream | Developer tools: game data extractors, launchers and the Living World script |
| `src/`, `sdk/`, `CMakeLists.txt` | upstream | The HelloMenu sample, which `build.sh` does not build |
| `docs/` | upstream, and the fork's documents | Documentation, indexed in [README.md](README.md) |
| `probe/` | fork | The A/B probe |
| `.github/labels.json` | fork | The repository's label definitions |
| `CLAUDE.md` | fork | The fork's conventions |

## Quick Start

Needs: Go 1.24.7 or later, `clang`, `lld` (for `lld-link`), `llvm-dlltool` and Python 3, with `clang++`, `lld-link` and `llvm-dlltool` on `PATH` under those names. From a clean clone, run:

```sh quickstart
bash build.sh
```

It worked when the command exits 0 and its last line reads `Built build/ViceNet-<version>-vise.zip`. The build writes into the tree.

## Usage

- Install a build with `install.bat` from the built zip, with the game closed, as upstream's `INSTALL.txt` in the zip describes.
- Unit tests: `go test ./...` in `companion/`.
- End-to-end test after a build: `python3 tests/integration.py build/vicenet-linux`.

## Syncing with upstream

1. The user presses **Sync fork** on GitHub.
2. Where GitHub reports a conflict, a session merges `upstream/main` into a branch cut from `main`, resolves the conflict and opens a pull request into `main`.
3. A conflict in `docs/ACTIONS.md`, `docs/TRIGGERS.md` or `docs/API.md` is resolved by running `bash build.sh`.
4. After the sync, `bash build.sh` passes. A fork file an upstream rename broke is fixed in the fork file.

`main` is never rebased, and `gh repo sync --force` is never run.

## Upstream-owned files the fork changes

| File | Change | Decision record |
| --- | --- | --- |
| `companion/web.go` | `runWeb` wraps the dashboard handler in `forkWebGuard` | [ADR-VIC-6](adr/ADR-VIC-1-fork-setup-origin-guard/nested/ADR-VIC-6-dashboard-origin-guard.md) |

## Documentation

The index of `docs/` is [README.md](README.md).
