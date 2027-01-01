# ViceNET fork conventions

`PvtKaefsky/ViceNET` is a fork of `trevaun23/ViceNET`. These rules keep every fork change mergeable with each upstream release. The fork's front page is [docs/fork.md](docs/fork.md).

## Upstream

- The upstream is `trevaun23/ViceNET`, branch `main`, reached through a git remote named `upstream`.
- A path is upstream-owned where it exists on `upstream/main`. Every other path is fork-owned.
- No session pushes to upstream, opens a pull request there or files an issue there. An issue that belongs upstream is drafted in the session's report for the user to file.

## Where fork changes go

- Fork features go into fork-owned files.
- In `companion/`, a fork file is a new Go file named `fork_<name>.go`, with its tests beside it in `fork_<name>_test.go`.
- A fork file registers itself through the Plugin Hub (`registerPlugin` from `init()`, in `companion/pluginhub.go`) or through another `init()` seam: `registerExternalDecorator`, `registerEventSchema` or `metaDefine`.
- A fork Plugin Hub ID starts with `fork_`.
- An upstream-owned file changes only where no seam can do the job, in the fewest lines.
- Each upstream-owned file the fork changes is listed in [docs/fork.md](docs/fork.md) with the decision record that explains the change.
- The fork never changes upstream's version lines, `README.md` or `CHANGELOG.md`, and publishes no releases.
- `plugin/src/vicenet.cpp` changed in 52 of upstream's 62 non-merge commits from 2026-12-09 to 2026-12-19. A task that needs it changed goes to the user before any work starts.

## Documentation

- `docs/fork.md` carries what the harness asks of a root `README.md`: purpose, how it works, structure, usage, the Quick Start and the link to the docs index. The root `README.md` stays upstream's.
- `docs/README.md` indexes `docs/`.
- `docs/ACTIONS.md`, `docs/TRIGGERS.md` and `docs/API.md` are build outputs of `bash build.sh`. Nobody edits them by hand. A conflict in them is resolved by running `bash build.sh`.
- The spec is `docs/requirements.md`.

## Comments

- In upstream-owned files, upstream's comment style stays and no existing comment is removed.
- A line the fork adds to an upstream-owned file carries no comment.
- Fork-owned code follows the harness's code comment rule: no comments.

## Syncing with upstream

- The user takes upstream releases with GitHub's **Sync fork** button.
- Where GitHub reports a conflict, a session merges `upstream/main` into a branch cut from `main` and resolves the conflict through a pull request.
- `main` is never rebased, and `gh repo sync --force` is never used.
- A fork change that serves neither Russian nor the controller stays while it merges by itself. Where upstream has rewritten its place, upstream's version is taken without asking, except for a change that protects saves, settings, keys or the dashboard, or that prevents a crash.
- After every sync, `bash build.sh` passes. A fork file that an upstream rename broke is fixed in the fork file.
- A fix that helps every ViceNET user is also offered upstream by the user. When upstream merges an equivalent fix, the fork removes its own copy in the sync that brings it in.

## Commands

| Check | Command | Needs |
| --- | --- | --- |
| Full check | `bash build.sh` | Go 1.24.7 or later, `clang++`, `lld-link`, `llvm-dlltool`, Python 3 |
| Unit tests | `go test -timeout 40m ./...` in `companion/` | Go 1.24.7 or later |
| End-to-end test | `python3 tests/integration.py build/vicenet-linux`, after a build | Python 3 |
| A/B probe | `scripts/ab-probe.sh <repo> <baseline-ref> <candidate-ref>` from the harness, with `probe/` | Docker |

- `bash build.sh` writes into the tree, so a check runs it in a clone or worktree nothing else uses.
- The companion is one Go package. A fork file can collide with an upstream top-level identifier, so a change in `companion/` runs `go build ./...` and `go test -timeout 40m ./...` there.
- In-game behaviour has no automated check. A change that shows only in game ends its report with a manual check for the user.
