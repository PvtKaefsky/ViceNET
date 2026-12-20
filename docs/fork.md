# ViceNET fork

`PvtKaefsky/ViceNET` is a personal fork of [trevaun23/ViceNET](https://github.com/trevaun23/ViceNET), an unofficial GTA VI mod that gives story-mode NPCs LLM-driven dialogue, memory, voices and actions. The mod itself is described in upstream's [README.md](../README.md). The fork adds its own changes while staying mergeable with every upstream release.

## How the fork relates to upstream

- Fork builds keep upstream's version string. The fork publishes no releases.
- Fork changes live in fork-owned files, which do not exist on `upstream/main`. An upstream-owned file changes only where no seam can do the job, and the table below lists each one.
- A fix that helps every ViceNET user lands in the fork first and is offered upstream by the user.
- The rules for coding sessions are in [CLAUDE.md](../CLAUDE.md).

## How it works

The in-game plugin `ViceNet.asi` talks to the companion `ViceNet.exe` over the named pipe `\\.\pipe\ViceNet`. The companion calls the LLM, TTS and STT providers the user configures, and serves the dashboard and HTTP API on `127.0.0.1`. The fork's dashboard guard refuses a foreign `Host` and cross-origin writes before a request reaches the dashboard. With the language set to Russian, the fork's reviewed dictionary supplies the in-game and dashboard text, and the in-game HUD draws Cyrillic in VISE's default font. Controller buttons and button combinations can be bound to ViceNet's keys. [architecture.md](architecture.md) has the details.

## Structure

| Path | Owner | Contents |
| --- | --- | --- |
| `plugin/` | upstream | The in-game plugin, C++ cross-compiled with `clang++` and `lld-link` |
| `companion/` | upstream, and the fork's `fork_*.go` files | The Go companion, its dashboard and its tests |
| `companion/fork_webguard.go` | fork | The dashboard guard |
| `companion/fork_text.go` | fork | Rune-safe capitalization and byte cuts, the offline re-embedding of memories, and the Russian forms of three text heuristics |
| `companion/fork_i18n.go`, `companion/fork_i18n_ru.json` | fork | The reviewed Russian dictionary, its lookup for the HUD and the in-game settings page, and `GET /api/fork/state` |
| `companion/fork_keys.go` | fork | Controller bindings: held buttons, combination matching and button names |
| `companion/web/fork_pad.js` | fork | The dashboard's controller capture, button names and notes next to bindings and the language setting |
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
| `companion/actions.go` | `speechLabelRe` accepts letters of any script, and the label check calls `isSpeechLabel` | [ADR-VIC-18](adr/ADR-VIC-15-russian-ui-controller-bindings/nested/ADR-VIC-18-russian-text-companion.md) |
| `companion/buckmoney.go` | The payment check calls `paidBefore` | [ADR-VIC-18](adr/ADR-VIC-15-russian-ui-controller-bindings/nested/ADR-VIC-18-russian-text-companion.md) |
| `companion/game.go` | The key event handler calls `padTrack`, and the status report handler calls `padReport` | [ADR-VIC-19](adr/ADR-VIC-15-russian-ui-controller-bindings/nested/ADR-VIC-19-russian-dictionary-controller-ui.md) |
| `companion/gamenames.go` | Capitalization calls `upFirst` | [ADR-VIC-18](adr/ADR-VIC-15-russian-ui-controller-bindings/nested/ADR-VIC-18-russian-text-companion.md) |
| `companion/gamesettings.go` | Each in-game settings row passes through `gsLocal` | [ADR-VIC-19](adr/ADR-VIC-15-russian-ui-controller-bindings/nested/ADR-VIC-19-russian-dictionary-controller-ui.md) |
| `companion/gameui.go` | `gameUIx` and `gameUIReq` cap a translated title and body with `uiText` again | [ADR-VIC-18](adr/ADR-VIC-15-russian-ui-controller-bindings/nested/ADR-VIC-18-russian-text-companion.md) |
| `companion/guardrails.go` | `grWordRe` matches words in any script, and `tameFillers`, `plainThought` and `varyOpener` call `upFirst` | [ADR-VIC-18](adr/ADR-VIC-15-russian-ui-controller-bindings/nested/ADR-VIC-18-russian-text-companion.md) |
| `companion/hub.go` | `jobLabel` calls `upFirst` | [ADR-VIC-18](adr/ADR-VIC-15-russian-ui-controller-bindings/nested/ADR-VIC-18-russian-text-companion.md) |
| `companion/hudnotices.go` | The help notice caps its translated text with `uiText` again | [ADR-VIC-18](adr/ADR-VIC-15-russian-ui-controller-bindings/nested/ADR-VIC-18-russian-text-companion.md) |
| `companion/i18n.go` | `translatable` needs a Latin letter, lookups go through `i18nGet`, `GET /api/i18n` overlays the dictionary, and `registerI18n` calls `registerForkRoutes` | [ADR-VIC-19](adr/ADR-VIC-15-russian-ui-controller-bindings/nested/ADR-VIC-19-russian-dictionary-controller-ui.md) |
| `companion/mapicons.go` | `meetupIcons` cuts with `cutBytes` | [ADR-VIC-18](adr/ADR-VIC-15-russian-ui-controller-bindings/nested/ADR-VIC-18-russian-text-companion.md) |
| `companion/memory.go` | `tokenRe` matches words in any script, one-letter words are counted in runes, and `loadMemories` calls `reembedLocal` | [ADR-VIC-18](adr/ADR-VIC-15-russian-ui-controller-bindings/nested/ADR-VIC-18-russian-text-companion.md) |
| `companion/names.go` | `cleanNamePart` cuts with `cutBytes` | [ADR-VIC-18](adr/ADR-VIC-15-russian-ui-controller-bindings/nested/ADR-VIC-18-russian-text-companion.md) |
| `companion/nativeui.go` | Menu rows and settings rows pass through `hudText` | [ADR-VIC-19](adr/ADR-VIC-15-russian-ui-controller-bindings/nested/ADR-VIC-19-russian-dictionary-controller-ui.md) |
| `companion/phoneui.go` | A contact's last message in the phone list is marked with `hudRaw` | [ADR-VIC-19](adr/ADR-VIC-15-russian-ui-controller-bindings/nested/ADR-VIC-19-russian-dictionary-controller-ui.md) |
| `companion/playerbio.go` | `playerBioFor` calls `upFirst` | [ADR-VIC-18](adr/ADR-VIC-15-russian-ui-controller-bindings/nested/ADR-VIC-18-russian-text-companion.md) |
| `companion/plugin_fightsum.go` | `fsAccount` calls `upFirst` in two places | [ADR-VIC-18](adr/ADR-VIC-15-russian-ui-controller-bindings/nested/ADR-VIC-18-russian-text-companion.md) |
| `companion/rapport.go` | The introduction check calls `introducesSelf` | [ADR-VIC-18](adr/ADR-VIC-15-russian-ui-controller-bindings/nested/ADR-VIC-18-russian-text-companion.md) |
| `companion/ui.go` | HUD text passes through `hudText`, wrapped speech is marked with `hudRaw`, and `keyIs` and `keyName` hand controller bindings to `padIs` and `padName` | [ADR-VIC-19](adr/ADR-VIC-15-russian-ui-controller-bindings/nested/ADR-VIC-19-russian-dictionary-controller-ui.md) |
| `companion/web/index.html` | The last line loads `fork_pad.js` | [ADR-VIC-19](adr/ADR-VIC-15-russian-ui-controller-bindings/nested/ADR-VIC-19-russian-dictionary-controller-ui.md) |
| `companion/web.go` | `runWeb` wraps the dashboard handler in `forkWebGuard` | [ADR-VIC-6](adr/ADR-VIC-1-fork-setup-origin-guard/nested/ADR-VIC-6-dashboard-origin-guard.md) |
| `plugin/defs/user32.def` | Imports `ToUnicodeEx` and `GetKeyboardLayout` | [ADR-VIC-17](adr/ADR-VIC-15-russian-ui-controller-bindings/nested/ADR-VIC-17-plugin-cyrillic-pad-input.md) |
| `plugin/shim/windows.h` | Declares `ToUnicodeEx` and `GetKeyboardLayout` | [ADR-VIC-17](adr/ADR-VIC-15-russian-ui-controller-bindings/nested/ADR-VIC-17-plugin-cyrillic-pad-input.md) |
| `plugin/src/vicenet.cpp` | The HUD font fallback, codepoint-safe `fit` and `tail`, the game window's keyboard layout, and controller buttons through the `vicenet_pad` event | [ADR-VIC-17](adr/ADR-VIC-15-russian-ui-controller-bindings/nested/ADR-VIC-17-plugin-cyrillic-pad-input.md) |

## Known limits

| Area | Limit |
| --- | --- |
| HUD font | Until VISE's `load_font` atlas has Cyrillic, a HUD or phone line holding a character beyond U+00FF draws in VISE's default font, which is smaller than ViceNet's. The fallback switches itself off for a font whose atlas draws Cyrillic. |
| Notices | A translated notice title and body are capped at 250 bytes, about 123 Cyrillic letters, where English ones reach 247 letters. |
| ASCII text | Text upstream keeps ASCII with `asciiOnly`, such as the `TALK - NAME` prompt and phone roles, stays ASCII. |
| Text heuristics | Only `speechLabelRe`, `payWordRe` and `rpIntroRe` have Russian forms. The fillers, vocatives and openers in `guardrails.go`, `affirmThirdRe`, the emote and tone patterns, `placeWordRe` and `styleWordRe` stay English-only. |
| Text heuristics | Like the English ones, the Russian forms match wrongly on lines such as `Дам адрес: дом 400`, counted as a payment, and `Зови меня когда понадобится`, counted as an introduction. |
| HUD translation | HUD rows built at runtime from names stay English. |
| HUD translation | A fixed HUD string equal to a recent speech line stays English until the speech marks reset, which happens above 512 marks. |
| HUD translation | `Run` has one translation, `Бег`, for both the walking pace and the dashboard's button that runs an action. |
| Controller | The game still sees every bound button. VISE's Luau API at `9fea479` (v0.9.1) has no call that keeps a button from the game. |
| Controller | The PS button and the touchpad have no virtual-key code and cannot be bound. |
| Controller | A combination holds controller buttons only, never keys mixed with buttons. |
| Controller | An upstream build reads a combination as its last button alone. |
| Controller | A talk key bound to a combination fires on its last button alone, whatever buttons are held, because `NPCKEY` carries one byte. |
| Controller | Where two bindings tie on the most buttons, `keyIs` matches both, and the first in the companion's order runs. |
| Controller | If the game closes while a button is held, the companion keeps that button held until it sees the button's release or a status report with no controller. |
| Controller | Any VISE script or plugin can emit `vicenet_pad`, so a forged press of a bound button can start text-box capture for up to 1.5 s. |
| Controller | A controller binding needs VISE 0.5.0 or later with ABI 1.3 and the `"events"` capability. VISE reads DualSense and DualShock pads through the runner's own SDL3, and other pads through XInput, as VISE's `docs/luau-cookbook.md` section "Gamepad" at `9fea479` states. |

## Documentation

The index of `docs/` is [README.md](README.md).
