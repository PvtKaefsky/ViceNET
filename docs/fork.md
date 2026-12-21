# ViceNET fork

`PvtKaefsky/ViceNET` is a personal fork of [trevaun23/ViceNET](https://github.com/trevaun23/ViceNET), an unofficial GTA VI mod that gives story-mode NPCs LLM-driven dialogue, memory, voices and actions. The mod itself is described in upstream's [README.md](../README.md). The fork adds its own changes while staying mergeable with every upstream release.

## How the fork relates to upstream

- Fork builds keep upstream's version string. The fork publishes no releases.
- Fork changes live in fork-owned files, which do not exist on `upstream/main`. An upstream-owned file changes only where no seam can do the job, and the table below lists each one.
- A fix that helps every ViceNET user lands in the fork first and is offered upstream by the user.
- The rules for coding sessions are in [CLAUDE.md](../CLAUDE.md).

## How it works

The in-game plugin `ViceNet.asi` talks to the companion `ViceNet.exe` over the named pipe `\\.\pipe\ViceNet`. The companion calls the LLM, TTS and STT providers the user configures, and serves the dashboard and HTTP API on `127.0.0.1`. The fork's dashboard guard refuses a foreign `Host` and cross-origin writes before a request reaches the dashboard. With the language set to Russian, the fork's reviewed dictionary supplies the in-game and dashboard text, its templates translate text built at runtime around names and numbers, and the in-game HUD and phone draw Cyrillic at full size in `vicenet_ru.ttf`, a copy of ViceNet's font whose Latin-1 slots hold the Cyrillic letters. Select settings saved as their Russian labels are put back to their values at start and on save. Controller buttons, the PS button and the touchpad included, and button combinations can be bound to ViceNet's keys, and both phone versions work with a controller. In a phone conversation, the `meta` role gets the thread's context and writes three suggested replies, and push-to-talk sends the dictation audio and the known names to the speech-to-text provider. A Russian player sees people's names in Cyrillic: the `meta` role writes each name's Cyrillic form, the translation cache keeps that form, and it is for display only, so stored names, prompts, saves, logs and API replies keep the original. A bottom subtitle's speaker name and its line go to the drawer as one text item, with the name as an inline run that the drawer measures. The probe's `luau-load` check loads the two Luau scripts the plugin writes in a Luau VM built as VISE 0.9.1 builds it. [architecture.md](architecture.md) has the details.

## Structure

| Path | Owner | Contents |
| --- | --- | --- |
| `plugin/` | upstream | The in-game plugin, C++ cross-compiled with `clang++` and `lld-link` |
| `companion/` | upstream, and the fork's `fork_*.go` files | The Go companion, its dashboard and its tests |
| `companion/fork_webguard.go` | fork | The dashboard guard |
| `companion/fork_text.go` | fork | Rune-safe capitalization and byte cuts, the offline re-embedding of memories, and the Russian forms of three text heuristics |
| `companion/fork_i18n.go`, `companion/fork_i18n_ru.json` | fork | The reviewed Russian dictionary with its templates, its lookup for the HUD and the in-game settings page, the per-frame speech marks, the `PAUSELABEL` and `KITWORDS` messages, the native `TALK` prompt's label, and `GET /api/fork/state` |
| `companion/fork_choices.go` | fork | The repair of select choices saved as translations, at start and in `POST /api/settings` and `POST /api/fw/plugins/{id}` |
| `companion/fork_phonepad.go` | fork | The phone's controller buttons, `PHONECTL`, the phone's hints, 24-hour stamps and translated rows |
| `companion/fork_suggest.go` | fork | The three suggested replies in a phone conversation |
| `companion/fork_dictate.go` | fork | Push-to-talk dictation into a phone conversation's message field |
| `companion/fork_names.go` | fork | Names in Cyrillic: the name writer, the cached name forms, display names and speaker labels |
| `companion/fork_ovruns.go` | fork | The run layout of ViceNet.exe's overlay: splitting a text item into runs, the name run included, placing them and choosing their colours |
| `companion/fork_keys.go` | fork | Controller bindings: held buttons, combination matching and button names |
| `companion/web/fork_pad.js` | fork | The dashboard's controller capture, button names and notes next to bindings and the language setting |
| `companion/web/fork_i18n_ext.js` | fork | The dashboard's option values, page chrome on excluded routes, page title, dialogs and display-only translation of memories and bios |
| `plugin/src/fork_cmap.h` | fork | The `cmap` rewrite that writes `vicenet_ru.ttf` |
| `plugin/tests/` | fork | The check of the `cmap` rewrite, `fork_cmap_check.sh` |
| `plugin/tests/fork_luau_load_test.sh` | fork | The checks that `luau-load` fails with `utf8` put back in the written Luau and passes on the plugin as it is |
| `plugin/tests/fork_vicenet_apps_test.luau` | fork | The Luau test that `luau-load` runs in the same chunk as the written `vicenet_apps.luau`: the Cyrillic map, `fit`, `tail` and the subtitle name run |
| `gamedata/`, `package/` | upstream | Game data tables and the release's installers, licences and voices |
| `tests/` | upstream | The end-to-end test `tests/integration.py` |
| `tests/fork_dashboard_i18n.js` | fork | The headless browser check of the Russian dashboard |
| `tools/` | upstream | Developer tools: game data extractors, launchers and the Living World script |
| `src/`, `sdk/`, `CMakeLists.txt` | upstream | The HelloMenu sample, which `build.sh` does not build |
| `docs/` | upstream, and the fork's documents | Documentation, indexed in [README.md](README.md) |
| `probe/` | fork | The A/B probe |
| `probe/luau_load.sh` | fork | The `luau-load` check: rebuilds the written scripts, compiles the loader and runs each script and its test |
| `probe/luau_load.cpp` | fork | The loader: reports each use of a forbidden global, then runs a script's top level in a VM opened as VISE opens it |
| `probe/luau_scripts.py` | fork | Rebuilds `vicenet_ui.luau` and `vicenet_apps.luau` from the `appendS` and `appendU` calls in `plugin/src/vicenet.cpp`, with stand-ins for run-time values and the same line numbers |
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
- Headless dashboard check, with Node and Playwright, which `build.sh` does not run: `go build -o <bin> .` in `companion/`, then `node tests/fork_dashboard_i18n.js <bin>` from the root. It exits 0 on pass, 1 on fail and 2 on a setup failure, and uses port 18093.
- Font remap check: `bash plugin/tests/fork_cmap_check.sh [<font.ttf>]`. It needs network access, `curl`, `sha256sum` and `clang++`, or the compiler `CXX` names. It downloads VISE's `overlay_asset_validation.hpp` and imgui's `imstb_truetype.h`, both pinned by SHA-256, and tests a TrueType font with Cyrillic: the one its argument names, or `/usr/share/fonts/truetype/dejavu/DejaVuSans.ttf`. It exits 2 where that font file is absent.
- Luau load check: `bash probe/luau_load.sh plugin/src/vicenet.cpp plugin/tests`, then `bash plugin/tests/fork_luau_load_test.sh`. They need Python 3, `clang++` or the compiler `CXX` names, and `LUAU_DIR` naming a folder with the `include/` and `lib/` of Luau built at VISE 0.9.1's pinned commit `3d91c9d5c280c95bfc4be63aac46012cf861d394`. The probe image builds that Luau into `/opt/luau`, the default, and `probe/checks.sh` runs both as the check `luau-load`. The check exits 1 and prints `<script>:<line>: <error>` where a script uses a forbidden global or its top level raises an error.
- Game lines: each `game line not written down: <name> [<kind>]: <reason>` line in `ViceNet.log` ends with one of these reasons: `speech-to-text off`, `replaced by a newer line`, `no end within 20 s`, `not written within 20 s`, `too short (<seconds> s)`, `too long (<seconds> s)`, `an AI voice was playing`, `too far`, `three lines already being written down`, `no audio captured`, `too quiet (level <level>)`, `speech-to-text error: <error>` or `taken as noise`. The table in [requirements.md](requirements.md), section "Game-line placeholders and why a game line is not written down", gives when each applies.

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
| `companion/config.go` | `loadConfig` calls `repairChoices` before it checks `speaker_strictness` | [ADR-VIC-36](adr/ADR-VIC-32-russian-followup/nested/ADR-VIC-36-russian-choice-repair.md) |
| `companion/convo.go` | `onVanillaSpeech` passes the placeholder text through `hudText`, and hands the reason a game line is dropped to `vanillaPend` and `logVanillaPlaceholder` | [ADR-VIC-53](adr/ADR-VIC-49-vise-load-russian-names/nested/ADR-VIC-53-subtitle-names-placeholders.md) |
| `companion/game.go` | The key event handler calls `padTrack`, the status report handler calls `padReport`, and `sendGameSettings` calls `sendPauseLabel` | [ADR-VIC-19](adr/ADR-VIC-15-russian-ui-controller-bindings/nested/ADR-VIC-19-russian-dictionary-controller-ui.md), [ADR-VIC-39](adr/ADR-VIC-32-russian-followup/nested/ADR-VIC-39-russian-companion-phone-pad.md) |
| `companion/gamenames.go` | Capitalization calls `upFirst` | [ADR-VIC-18](adr/ADR-VIC-15-russian-ui-controller-bindings/nested/ADR-VIC-18-russian-text-companion.md) |
| `companion/gamesettings.go` | Each in-game settings row passes through `gsLocal` | [ADR-VIC-19](adr/ADR-VIC-15-russian-ui-controller-bindings/nested/ADR-VIC-19-russian-dictionary-controller-ui.md) |
| `companion/gameui.go` | `gameUIx` and `gameUIReq` cap a translated title and body with `uiText` again, and `gameUIx` translates choice answers with `tr` | [ADR-VIC-18](adr/ADR-VIC-15-russian-ui-controller-bindings/nested/ADR-VIC-18-russian-text-companion.md), [ADR-VIC-39](adr/ADR-VIC-32-russian-followup/nested/ADR-VIC-39-russian-companion-phone-pad.md) |
| `companion/guardrails.go` | `grWordRe` matches words in any script, and `tameFillers`, `plainThought` and `varyOpener` call `upFirst` | [ADR-VIC-18](adr/ADR-VIC-15-russian-ui-controller-bindings/nested/ADR-VIC-18-russian-text-companion.md) |
| `companion/hub.go` | `jobLabel` calls `upFirst` | [ADR-VIC-18](adr/ADR-VIC-15-russian-ui-controller-bindings/nested/ADR-VIC-18-russian-text-companion.md) |
| `companion/hudnotices.go` | The help notice caps its translated text with `uiText` again | [ADR-VIC-18](adr/ADR-VIC-15-russian-ui-controller-bindings/nested/ADR-VIC-18-russian-text-companion.md) |
| `companion/i18n.go` | `translatable` needs a Latin letter, lookups go through `i18nGet`, `GET /api/i18n` overlays the dictionary, and `registerI18n` calls `registerForkRoutes` | [ADR-VIC-19](adr/ADR-VIC-15-russian-ui-controller-bindings/nested/ADR-VIC-19-russian-dictionary-controller-ui.md) |
| `companion/mapicons.go` | `meetupIcons` cuts with `cutBytes` | [ADR-VIC-18](adr/ADR-VIC-15-russian-ui-controller-bindings/nested/ADR-VIC-18-russian-text-companion.md) |
| `companion/meetblips.go` | `placeMeetBlip` passes the blip label through `hudText` | [ADR-VIC-39](adr/ADR-VIC-32-russian-followup/nested/ADR-VIC-39-russian-companion-phone-pad.md) |
| `companion/memory.go` | `tokenRe` matches words in any script, one-letter words are counted in runes, and `loadMemories` calls `reembedLocal` | [ADR-VIC-18](adr/ADR-VIC-15-russian-ui-controller-bindings/nested/ADR-VIC-18-russian-text-companion.md) |
| `companion/names.go` | `cleanNamePart` cuts with `cutBytes` | [ADR-VIC-18](adr/ADR-VIC-15-russian-ui-controller-bindings/nested/ADR-VIC-18-russian-text-companion.md) |
| `companion/nativeui.go` | Menu rows, settings rows and `BLIP` labels pass through `hudText`, and `promptLabel` calls `talkLabel` | [ADR-VIC-19](adr/ADR-VIC-15-russian-ui-controller-bindings/nested/ADR-VIC-19-russian-dictionary-controller-ui.md), [ADR-VIC-39](adr/ADR-VIC-32-russian-followup/nested/ADR-VIC-39-russian-companion-phone-pad.md) |
| `companion/npcmanage.go` | `showCtxGroup` passes the heading and the choices through `hudText` | [ADR-VIC-39](adr/ADR-VIC-32-russian-followup/nested/ADR-VIC-39-russian-companion-phone-pad.md) |
| `companion/overlay_windows.go` | `ovSurface.text` splits, places and colours runs through `ovSplit`, `ovPlace` and `ovPieceRGB`, and draws a name run twice for its bold look | [ADR-VIC-53](adr/ADR-VIC-49-vise-load-russian-names/nested/ADR-VIC-53-subtitle-names-placeholders.md) |
| `companion/phone.go` | `msgStamp` takes its clock format from `stampClock` | [ADR-VIC-39](adr/ADR-VIC-32-russian-followup/nested/ADR-VIC-39-russian-companion-phone-pad.md) |
| `companion/phoneapp.go` | The phone view's contact rows, items and header pass through `phoneRowName`, `phoneSub`, `pvLocal`, `phoneHint` and `tr`, a conversation gets `suggestItems`, a contact item carries the typing flag, `appStatus` reports `hud`, and the status log line calls `phoneState` | [ADR-VIC-39](adr/ADR-VIC-32-russian-followup/nested/ADR-VIC-39-russian-companion-phone-pad.md) |
| `companion/phonegroupsui.go` | Group and number pages pass their labels through `hudText` and their hints through `phoneHint` | [ADR-VIC-39](adr/ADR-VIC-32-russian-followup/nested/ADR-VIC-39-russian-companion-phone-pad.md) |
| `companion/phoneui.go` | A contact's last message in the phone list is marked with `hudRaw`, and the standalone phone's rows, hints, header and messages pass through `phoneRowName`, `phoneSub`, `phoneHint`, `phoneMsgText`, `hudText` and `drawSuggestions` | [ADR-VIC-19](adr/ADR-VIC-15-russian-ui-controller-bindings/nested/ADR-VIC-19-russian-dictionary-controller-ui.md), [ADR-VIC-39](adr/ADR-VIC-32-russian-followup/nested/ADR-VIC-39-russian-companion-phone-pad.md) |
| `companion/playerbio.go` | `playerBioFor` calls `upFirst` | [ADR-VIC-18](adr/ADR-VIC-15-russian-ui-controller-bindings/nested/ADR-VIC-18-russian-text-companion.md) |
| `companion/plugin_fightsum.go` | `fsAccount` calls `upFirst` in two places | [ADR-VIC-18](adr/ADR-VIC-15-russian-ui-controller-bindings/nested/ADR-VIC-18-russian-text-companion.md) |
| `companion/rapport.go` | The introduction check calls `introducesSelf` | [ADR-VIC-18](adr/ADR-VIC-15-russian-ui-controller-bindings/nested/ADR-VIC-18-russian-text-companion.md) |
| `companion/ui.go` | HUD text passes through `hudText`, wrapped speech is marked with `hudRaw`, `keyIs` and `keyName` hand controller bindings to `padIs` and `padName`, `render` calls `hudRawFrame`, opening and closing the phone call `phoneCtl` and `phoneCtlOff`, the tile keeps an open phone, and `uiKey` hands phone keys to `dictateKey` and `forkPhoneKey`, a subtitle carries its speaker label from `speakerLabel`, and `render` sends a bottom subtitle's first line as one item with the name run through `textRawS` | [ADR-VIC-19](adr/ADR-VIC-15-russian-ui-controller-bindings/nested/ADR-VIC-19-russian-dictionary-controller-ui.md), [ADR-VIC-39](adr/ADR-VIC-32-russian-followup/nested/ADR-VIC-39-russian-companion-phone-pad.md), [ADR-VIC-53](adr/ADR-VIC-49-vise-load-russian-names/nested/ADR-VIC-53-subtitle-names-placeholders.md) |
| `companion/vanilla.go` | `vanillaUnheard` and `logVanillaPlaceholder` take the reason a game line was dropped, the log line ends with it, and `vanillaWords`, `vanillaTextWhy`, `vanillaCheckWhy` and `vanillaClipWhy` find it | [ADR-VIC-53](adr/ADR-VIC-49-vise-load-russian-names/nested/ADR-VIC-53-subtitle-names-placeholders.md) |
| `companion/voices.go` | `harvestEnd` takes its checks from `vanillaTextWhy` and `vanillaClipWhy` and passes their reason to `vanillaUnheard` | [ADR-VIC-53](adr/ADR-VIC-49-vise-load-russian-names/nested/ADR-VIC-53-subtitle-names-placeholders.md) |
| `companion/web/index.html` | The last lines load `fork_pad.js` and `fork_i18n_ext.js`, and the phone app's status line says when the game phone is put away | [ADR-VIC-19](adr/ADR-VIC-15-russian-ui-controller-bindings/nested/ADR-VIC-19-russian-dictionary-controller-ui.md), [ADR-VIC-39](adr/ADR-VIC-32-russian-followup/nested/ADR-VIC-39-russian-companion-phone-pad.md) |
| `companion/web.go` | `runWeb` wraps the dashboard handler in `forkWebGuard` and `forkChoices` | [ADR-VIC-6](adr/ADR-VIC-1-fork-setup-origin-guard/nested/ADR-VIC-6-dashboard-origin-guard.md), [ADR-VIC-36](adr/ADR-VIC-32-russian-followup/nested/ADR-VIC-36-russian-choice-repair.md) |
| `plugin/defs/user32.def` | Imports `ToUnicodeEx` and `GetKeyboardLayout` | [ADR-VIC-17](adr/ADR-VIC-15-russian-ui-controller-bindings/nested/ADR-VIC-17-plugin-cyrillic-pad-input.md) |
| `plugin/shim/windows.h` | Declares `ToUnicodeEx` and `GetKeyboardLayout` | [ADR-VIC-17](adr/ADR-VIC-15-russian-ui-controller-bindings/nested/ADR-VIC-17-plugin-cyrillic-pad-input.md) |
| `plugin/src/vicenet.cpp` | The HUD font fallback, the game window's keyboard layout, and controller buttons through the `vicenet_pad` event, `vicenet_ru.ttf` and the Luau recoding into it, the pause row's translated label, registered again while the pause menu is closed, the ui_kit word swap, the phone's `typing...` colour, suggestion rows and game-phone switch-off, the PS button and the touchpad, a 64,000-byte apps script buffer, the Cyrillic map and character-safe `fit` and `tail` built without the `utf8` library, and the Luau HUD's subtitle name run | [ADR-VIC-17](adr/ADR-VIC-15-russian-ui-controller-bindings/nested/ADR-VIC-17-plugin-cyrillic-pad-input.md), [ADR-VIC-37](adr/ADR-VIC-32-russian-followup/nested/ADR-VIC-37-russian-plugin-font-pause.md), [ADR-VIC-51](adr/ADR-VIC-49-vise-load-russian-names/nested/ADR-VIC-51-vise-utf8-name-runs.md), [ADR-VIC-58](adr/ADR-VIC-58-sync-upstream-2193/ADR-VIC-58-sync-upstream-2193.md) |

## Known limits

| Area | Limit |
| --- | --- |
| HUD font | A HUD or phone line holding a Cyrillic letter and a character that neither the font's atlas nor the remap draws, such as `№`, draws in VISE's default font, which is smaller than ViceNet's. The check runs after `…`, `—`, `–`, `„`, `“`, `”` and `’` are replaced. |
| HUD font | A Latin-1 letter such as `é` inside a line that also holds Cyrillic draws as the Cyrillic letter in its slot of `vicenet_ru.ttf`. |
| HUD font | Where the plugin cannot write `vicenet_ru.ttf`, it logs `vicenet_ru.ttf not written`, and Russian draws in VISE's default font. |
| Apps script | An apps script over 64,000 bytes is written cut off. |
| Pause menu | The `ViceNet Settings` row opens the settings menu only on VISE 0.9.1 or later. VISE 0.9.0 never calls the row's select callback (VISE #357). |
| Pause menu | The row registered again with a translated label may move below other mods' rows. |
| Notices | A translated notice title and body are capped at 250 bytes, about 123 Cyrillic letters, where English ones reach 247 letters. |
| ASCII text | Text upstream keeps ASCII with `asciiOnly`, such as phone roles, stays ASCII. |
| Talk prompt | The native `TALK - NAME` prompt sends the display name upper-cased, its Cyrillic letters kept, other letters through `asciiOnly`, cut to 60 bytes on a letter boundary. Only a look in game shows whether the game's font draws the Cyrillic letters. |
| Names | The dashboard shows a name form only where a text node holds exactly the original name. |
| Names | A subtitle already on screen keeps the original name when its name form arrives. |
| Names | Phone group headers show names as they are, because `hudText` puts no name forms in. |
| Names | The plugin cuts a map icon's name by bytes, `COMPNAME` at 47 and `VBLIP` at 63, which can split a Cyrillic letter. The companion sends no name form there. |
| Game lines | A `speech-to-text error` reason holds the error text as `transcribe` returns it. |
| Luau load check | The stub `vise` table accepts writes, where VISE's is read-only. |
| Luau load check | Top-level branches that need `ui_kit` or `phone_app` from `scripts\lib` are not run, since the stub `require` raises an error. |
| Luau load check | `fork_luau_load_test.sh` replaces three exact lines of `plugin/src/vicenet.cpp`: the `RMAP` fill loop, `local i = #s` and `local function isCont(s, i)`. A change to any of them stops the test until it is updated. |
| Records | The message of commit `cde14df` says the placeholders are 473 dictionary keys. They are 470: 485 keys, 484 descriptions, 470 after digits fold to `#`. |
| Text heuristics | Only `speechLabelRe`, `payWordRe` and `rpIntroRe` have Russian forms. The fillers, vocatives and openers in `guardrails.go`, `affirmThirdRe`, the emote and tone patterns, `placeWordRe` and `styleWordRe` stay English-only. |
| Text heuristics | Like the English ones, the Russian forms match wrongly on lines such as `Дам адрес: дом 400`, counted as a payment, and `Зови меня когда понадобится`, counted as an introduction. |
| HUD translation | A HUD row built at runtime stays English where no template in the reviewed dictionary matches it. |
| HUD translation | A fixed HUD string equal to a speech line drawn in the same HUD frame stays English in that frame. |
| HUD translation | The `Allow? ` label's width is measured on the English text in `ask.go`. |
| HUD translation | The in-game settings' select values, such as `auto`, `bottom` and `walk`, have no dictionary entries. |
| HUD translation | `Run` has one translation, `Бег`, for both the walking pace and the dashboard's button that runs an action. |
| Dashboard translation | Memories and bios on `#memory` and `#npc` are machine-translated for display only, the stored text stays English, and one over 600 bytes shows in English. |
| Dashboard translation | The generated API reference text on `#apidoc` stays English. |
| Dashboard translation | `POST /api/i18n/translate` returns no template matches, so a `confirm` or `prompt` text with a name in it stays English. |
| Dashboard | Upstream's `memory()` in `index.html` throws on a new data folder, whose memory reply carries no NPC list. |
| Controller | The game still sees every bound button. VISE's Luau API at `9fea479` (v0.9.1) has no call that keeps a button from the game. |
| Controller | A combination holds controller buttons only, never keys mixed with buttons. |
| Controller | An upstream build reads a combination as its last button alone. |
| Controller | A talk key bound to a combination fires on its last button alone, whatever buttons are held, because `NPCKEY` carries one byte. |
| Controller | Where two bindings tie on the most buttons, `keyIs` matches both, and the first in the companion's order runs. |
| Controller | If the game closes while a button is held, the companion keeps that button held until it sees the button's release or a status report with no controller. |
| Controller | Any VISE script or plugin can emit `vicenet_pad`, so a forged press of a bound button can start text-box capture for up to 1.5 s. |
| Controller | A controller binding needs VISE 0.5.0 or later with ABI 1.3 and the `"events"` capability. VISE reads DualSense and DualShock pads through the runner's own SDL3, and other pads through XInput, as VISE's `docs/luau-cookbook.md` section "Gamepad" at `9fea479` states. |
| Phone | A form that opens while push-to-talk dictation is held keeps the microphone recording until the next push-to-talk release in a conversation. |
| Phone | A dead contact's conversation still asks the `meta` role for suggestions when it opens. |
| Tests | `TestRolesAndMigration` fails under `go test -count=2`, on `main` too. |

## Documentation

The index of `docs/` is [README.md](README.md).
