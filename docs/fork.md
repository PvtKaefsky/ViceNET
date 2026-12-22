# ViceNET fork

`PvtKaefsky/ViceNET` is a personal fork of [trevaun23/ViceNET](https://github.com/trevaun23/ViceNET), an unofficial GTA VI mod that gives story-mode NPCs LLM-driven dialogue, memory, voices and actions. The mod itself is described in upstream's [README.md](../README.md). The fork adds its own changes while staying mergeable with every upstream release.

## How the fork relates to upstream

- Fork builds keep upstream's version string. The fork publishes no releases.
- Fork changes live in fork-owned files, which do not exist on `upstream/main`. An upstream-owned file changes only where no seam can do the job, and the table below lists each one.
- A fix that helps every ViceNET user lands in the fork first and is offered upstream by the user.
- The rules for coding sessions are in [CLAUDE.md](../CLAUDE.md).

## How it works

The in-game plugin `ViceNet.asi` talks to the companion `ViceNet.exe` over the named pipe `\\.\pipe\ViceNet`. The companion calls the LLM, TTS and STT providers the user configures, and serves the dashboard and HTTP API on `127.0.0.1`. The fork's dashboard guard refuses a foreign `Host` and cross-origin writes before a request reaches the dashboard. With the language set to Russian, the fork's reviewed dictionary supplies the in-game and dashboard text, its templates translate text built at runtime around names and numbers, and the in-game HUD and phone draw Cyrillic at full size in `vicenet_ru.ttf`, a copy of ViceNet's font whose Latin-1 slots hold the Cyrillic letters. Select settings saved as their Russian labels are put back to their values at start and on save. Controller buttons, the PS button and the touchpad included, and button combinations can be bound to ViceNet's keys, and both phone versions work with a controller. In a phone conversation, the `meta` role gets the thread's context and writes three suggested replies, and push-to-talk sends the dictation audio and the known names to the speech-to-text provider. A Russian player sees people's names in Cyrillic: the `meta` role writes each name's Cyrillic form, the translation cache keeps that form, and ViceNet shows it and matches Russian lines, orders and requests with it, while stored names, LLM prompts, saves, logs and API replies keep the original. A bottom subtitle's speaker name and its line go to the drawer as one text item, with the name as an inline run that the drawer measures. Orders, requests, sums and times in Russian are read as the English ones are. With local Whisper, the player's own words are transcribed before game lines. A save file that cannot be read is kept beside the new one with `.bad` in its name. ViceNet's phone draws in the game phone's tile while VISE's frame generation keeps the HUD from drawing, with its Cyrillic letters from a picture the fork ships. The probe's `luau-load` check loads the two Luau scripts the plugin writes in a Luau VM built as VISE 0.9.1 builds it. [architecture.md](architecture.md) has the details.

## Structure

| Path | Owner | Contents |
| --- | --- | --- |
| `plugin/` | upstream | The in-game plugin, C++ cross-compiled with `clang++` and `lld-link` |
| `companion/` | upstream, and the fork's `fork_*.go` files | The Go companion, its dashboard and its tests |
| `companion/fork_webguard.go` | fork | The dashboard guard |
| `companion/fork_text.go` | fork | Rune-safe capitalization and byte cuts, the offline re-embedding of memories, Russian beats and stress marks, and the Russian forms of three text heuristics |
| `companion/fork_i18n.go`, `companion/fork_i18n_ru.json` | fork | The reviewed Russian dictionary with its templates, its lookup for the HUD and the in-game settings page, the per-frame speech marks, the `PAUSELABEL` and `KITWORDS` messages, the native `TALK` prompt's label, and `GET /api/fork/state` |
| `companion/fork_choices.go` | fork | The repair of select choices saved as translations, at start and in `POST /api/settings` and `POST /api/fw/plugins/{id}` |
| `companion/fork_phonepad.go` | fork | The phone's controller buttons, `PHONECTL`, the phone's hints, 24-hour stamps and translated rows |
| `companion/fork_suggest.go` | fork | The three suggested replies in a phone conversation |
| `companion/fork_dictate.go` | fork | Push-to-talk dictation into a phone conversation's message field |
| `companion/fork_names.go` | fork | Names in Cyrillic: the name writer, the cached name forms, display names and speaker labels, and `latinNames`, which finds stored names in a Russian line by their case forms |
| `companion/fork_ovruns.go` | fork | The run layout of ViceNet.exe's overlay: splitting a text item into runs, the name run included, placing them and choosing their colours |
| `companion/fork_keys.go` | fork | Controller bindings: held buttons, combination matching and button names |
| `companion/fork_store.go`, `companion/fork_latereply.go` | fork | Saves: loading and writing save files, damaged files kept aside, the locks of a save chain switch, and replies dropped after one |
| `companion/fork_memory.go` | fork | Word matching for memories in Russian, and new embeddings for memories saved with another model |
| `companion/fork_people.go`, `companion/fork_traits.go` | fork | People: debt amounts, copies of a person, free ViceNet IDs, a person's new key in the stores, and personality values the player moved while a reply was written |
| `companion/fork_shared_events.go`, `companion/fork_gamevents.go` | fork | Events: texts and agreements that only their two participants know of, repeated attacks, a moved ride marker and a visit whose target is gone |
| `companion/fork_rideoff.go` | fork | Lines of a ride that was called off are dropped |
| `companion/fork_speech.go`, `companion/fork_voices.go`, `companion/fork_mute.go` | fork | Speech: the order of player clips and game lines, Russian Whisper phrases for silence, Windows and Pocket voices by language, resampling with a low-pass filter, and muting at volume 0 |
| `companion/fork_talk.go`, `companion/fork_emotecheck.go`, `companion/fork_gametexts.go`, `companion/fork_ownrussian.go` | fork | Conversation in Russian: common words, joining in, emote length, fixed phone texts, and text that is Russian already and is not translated |
| `companion/fork_orders.go`, `companion/fork_sums_times.go`, `companion/fork_jobwords.go`, `companion/fork_lookups.go`, `companion/fork_lore.go` | fork | Russian forms of the order and mood patterns, sums and times, job words as whole words, place lookups, and the choice of lore |
| `companion/fork_numbers.go` | fork | Whether a person gives the player their own phone number in what they say, and the story characters who are contacts |
| `companion/fork_findpeople.go` | fork | Finding a person by a description or a Russian name |
| `companion/fork_clothes_words.go`, `companion/fork_clothes_fit.go`, `companion/fork_youth_clothes.go`, `companion/fork_joboutfit.go` | fork | Clothing: Russian words, the match by sex, the rule for people under 18, and outfits a job gave |
| `companion/fork_callback.go`, `companion/fork_calllogs.go`, `companion/fork_dashsecret.go`, `companion/fork_dashsettings.go` | fork | Callback addresses kept on this PC, AI call logs deleted after 14 days, the masked DevBridge token, and rounding of whole-number settings |
| `companion/fork_overlay.go` | fork | The log line with the reason ViceNet's own window is hidden |
| `companion/web/fork_pad.js` | fork | The dashboard's controller capture, button names and notes next to bindings and the language setting |
| `companion/web/fork_i18n_ext.js` | fork | The dashboard's option values, page chrome on excluded routes, page title, dialogs and display-only translation of memories and bios |
| `companion/web/fork_dashboard.js` | fork | The dashboard's page refreshes, unsaved edits, settings saves and error messages |
| `companion/web/fork_panels.js` | fork | The dashboard's setup wizard, voice windows, World Knowledge, prompt previews and personality sliders |
| `plugin/src/fork_cmap.h` | fork | The `cmap` rewrite that writes `vicenet_ru.ttf` |
| `plugin/scripts/vicenet_fork_text.luau` | fork | The phone screen's text drawing: Cyrillic from the letter picture, other text through VISE's `ui_kit_draw`, and Latin letters where the picture does not load |
| `plugin/scripts/vicenet_fork_letters.png`, `plugin/scripts/vicenet_fork_letters.luau` | fork | The letter picture and the table of its rectangles, written by `tools/fork_phone_letters.py` |
| `plugin/tests/` | fork | The check of the `cmap` rewrite, `fork_cmap_check.sh` |
| `plugin/tests/fork_luau_load_test.sh` | fork | The checks that `luau-load` fails with `utf8` put back in the written Luau and passes on the plugin as it is |
| `plugin/tests/fork_vicenet_apps_test.luau` | fork | The Luau test that `luau-load` runs in the same chunk as the written `vicenet_apps.luau`: the Cyrillic map, `fit`, `tail` and the subtitle name run |
| `plugin/tests/fork_phone_tile_test.sh` | fork | The test that ViceNet's phone draws in the game phone's tile with no HUD callback |
| `plugin/tests/fork_phone_letters_test.sh` | fork | The test of the letter picture, its table and the Russian page on the game phone's screen |
| `plugin/tests/fork_plugin_check.sh`, `plugin/tests/fork_plugin_host.h`, `plugin/tests/fork_plugin_*_check.cpp` | fork | The checks that build the plugin's source against stand-in game natives and test its keys, natives, people, released animations and Russian text |
| `gamedata/`, `package/` | upstream | Game data tables and the release's installers, licences and voices |
| `tests/` | upstream | The end-to-end test `tests/integration.py` |
| `tests/fork_dashboard_i18n.js` | fork | The headless browser check of the Russian dashboard |
| `tests/fork_dashboard.js`, `tests/fork_dashboard_translate.js`, `tests/fork_panels.js` | fork | The headless browser checks of the `DASH` scenarios |
| `tools/` | upstream | Developer tools: game data extractors, launchers and the Living World script |
| `tools/fork_phone_letters.py` | fork | Makes the letter picture and its table from Roboto |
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
- The other headless dashboard checks take the same `<bin>` and give the same exit codes:

  | Command | Ports |
  | --- | --- |
  | `node tests/fork_dashboard.js <bin> [DASH-<n> ...]` | one from 20000 to 39999, taken from its process id |
  | `node tests/fork_panels.js <bin> [DASH-<n> ...]` | one from 20000 to 39999, taken from its process id |
  | `node tests/fork_dashboard_translate.js <bin>` | 18094 and 18095 |

  Outside Windows, every companion takes port 18095 for its game link, so `fork_dashboard_translate.js` runs with no other companion open.
- Font remap check: `bash plugin/tests/fork_cmap_check.sh [<font.ttf>]`. It needs network access, `curl`, `sha256sum` and `clang++`, or the compiler `CXX` names. It downloads VISE's `overlay_asset_validation.hpp` and imgui's `imstb_truetype.h`, both pinned by SHA-256, and tests a TrueType font with Cyrillic: the one its argument names, or `/usr/share/fonts/truetype/dejavu/DejaVuSans.ttf`. It exits 2 where that font file is absent.
- Luau load check: `bash probe/luau_load.sh plugin/src/vicenet.cpp plugin/tests`, then `bash plugin/tests/fork_luau_load_test.sh`. They need Python 3, `clang++` or the compiler `CXX` names, and `LUAU_DIR` naming a folder with the `include/` and `lib/` of Luau built at VISE 0.9.1's pinned commit `3d91c9d5c280c95bfc4be63aac46012cf861d394`. The probe image builds that Luau into `/opt/luau`, the default, and `probe/checks.sh` runs both as the check `luau-load`. The check exits 1 and prints `<script>:<line>: <error>` where a script uses a forbidden global or its top level raises an error.
- Phone tile check: `bash plugin/tests/fork_phone_tile_test.sh`, with what the Luau load check needs.
- Phone letters check: `bash plugin/tests/fork_phone_letters_test.sh`, with what the Luau load check needs. The probe's check `phone-tile` runs it and the phone tile check.
- Letter picture: `python3 tools/fork_phone_letters.py` writes the picture and its table, and `--check` exits 1 where the committed ones differ. It needs network access and `clang`, or the C compiler `CC` names, and downloads Roboto 2.138 and imgui's `imstb_truetype.h`, both pinned by SHA-256.
- Plugin checks: `bash plugin/tests/fork_plugin_check.sh`. They need Python 3 and `clang++` or the compiler `CXX` names.
- Game lines: each `game line not written down: <name> [<kind>]: <reason>` line in `ViceNet.log` ends with one of these reasons: `speech-to-text off`, `replaced by a newer line`, `no end within 20 s`, `not written within 20 s`, `too short (<seconds> s)`, `too long (<seconds> s)`, `an AI voice was playing`, `too far`, `three lines already being written down`, `another line already being written down`, `your own words come first`, `no audio captured`, `too quiet (level <level>)`, `speech-to-text error: <error>` or `taken as noise`. The table in [requirements.md](requirements.md), section "Game-line placeholders and why a game line is not written down", gives when each applies.

## Syncing with upstream

1. The user presses **Sync fork** on GitHub.
2. Where GitHub reports a conflict, a session merges `upstream/main` into a branch cut from `main`, resolves the conflict and opens a pull request into `main`.
3. A conflict in `docs/ACTIONS.md`, `docs/TRIGGERS.md` or `docs/API.md` is resolved by running `bash build.sh`.
4. After the sync, `bash build.sh` passes. A fork file an upstream rename broke is fixed in the fork file.

`main` is never rebased, and `gh repo sync --force` is never run.

## Upstream-owned files the fork changes

| File | Change | Decision record |
| --- | --- | --- |
| `build.sh` | Copies the `plugin/scripts/vicenet_fork_*` files into the release | [ADR-VIC-101](adr/ADR-VIC-70-audit-fixes-russian-phone/nested/ADR-VIC-101-phone-tile-cyrillic.md) |
| `companion/actionreg.go` | `callbackRedirect` refuses a redirect that takes a callback on this PC to another host, and `unregisterAPIAction` removes only actions the API registered | [ADR-VIC-77](adr/ADR-VIC-70-audit-fixes-russian-phone/nested/ADR-VIC-77-settings-engine-crashes.md), [ADR-VIC-95](adr/ADR-VIC-70-audit-fixes-russian-phone/nested/ADR-VIC-95-dashboard-wizard-voices.md) |
| `companion/actions.go` | `speechLabelRe` accepts letters of any script, and the label check calls `isSpeechLabel`. `AttackTarget` and the other actions on a person find them by Russian name or description, `cleanSpeech` removes only labels `pplSpeaker` knows, numbers keep their value through `paramText`, undressing is refused for a person treated as under 18, and one `ago` in an age | [ADR-VIC-18](adr/ADR-VIC-15-russian-ui-controller-bindings/nested/ADR-VIC-18-russian-text-companion.md), [ADR-VIC-87](adr/ADR-VIC-70-audit-fixes-russian-phone/nested/ADR-VIC-87-russian-orders-sums.md), [ADR-VIC-92](adr/ADR-VIC-70-audit-fixes-russian-phone/nested/ADR-VIC-92-minor-outfits-russian-names.md) |
| `companion/api.go` | Callback addresses go through `callbackIsLocal` and `callbackRedirect`, `touchMod` marks a known mod as connected, and `GET /api/v1/config` leaves out the DevBridge token | [ADR-VIC-77](adr/ADR-VIC-70-audit-fixes-russian-phone/nested/ADR-VIC-77-settings-engine-crashes.md), [ADR-VIC-97](adr/ADR-VIC-70-audit-fixes-russian-phone/nested/ADR-VIC-97-late-replies-mute-rest.md) |
| `companion/apimods.go` | `noteMod` marks a mod that comes back as connected | [ADR-VIC-79](adr/ADR-VIC-70-audit-fixes-russian-phone/nested/ADR-VIC-79-notices-lookups.md) |
| `companion/attackorder.go` | An attack goes to the person named, then to the person aimed at, then to the person described | [ADR-VIC-87](adr/ADR-VIC-70-audit-fixes-russian-phone/nested/ADR-VIC-87-russian-orders-sums.md) |
| `companion/audio116.go` | `bridgeLine` asks for no game line at voice volume 0 | [ADR-VIC-97](adr/ADR-VIC-70-audit-fixes-russian-phone/nested/ADR-VIC-97-late-replies-mute-rest.md) |
| `companion/awareness.go` | One `ago` in an age | [ADR-VIC-93](adr/ADR-VIC-70-audit-fixes-russian-phone/nested/ADR-VIC-93-voice-mute-leftovers.md) |
| `companion/bankslots.go` | `freeVoiceSlots` forgets only the voices `goneVoices` names | [ADR-VIC-79](adr/ADR-VIC-70-audit-fixes-russian-phone/nested/ADR-VIC-79-notices-lookups.md) |
| `companion/biorotate.go` | `bioTextFor` reads a Russian question through `bioCues` | [ADR-VIC-87](adr/ADR-VIC-70-audit-fixes-russian-phone/nested/ADR-VIC-87-russian-orders-sums.md) |
| `companion/bios.go` | `generateBioOpts` drops a reply that comes after a chain switch | [ADR-VIC-93](adr/ADR-VIC-70-audit-fixes-russian-phone/nested/ADR-VIC-93-voice-mute-leftovers.md) |
| `companion/bizevents.go` | `bizRun` counts a visitor as down only once they were seen down, and one `ago` in an age | [ADR-VIC-78](adr/ADR-VIC-70-audit-fixes-russian-phone/nested/ADR-VIC-78-rides-visits-texts.md), [ADR-VIC-93](adr/ADR-VIC-70-audit-fixes-russian-phone/nested/ADR-VIC-93-voice-mute-leftovers.md) |
| `companion/bringfriend.go` | `looksLikeName` accepts capitals of any script | [ADR-VIC-79](adr/ADR-VIC-70-audit-fixes-russian-phone/nested/ADR-VIC-79-notices-lookups.md) |
| `companion/buckmoney.go` | The payment check calls `paidBefore`. Russian sums are read through `ruMoney` | [ADR-VIC-18](adr/ADR-VIC-15-russian-ui-controller-bindings/nested/ADR-VIC-18-russian-text-companion.md), [ADR-VIC-87](adr/ADR-VIC-70-audit-fixes-russian-phone/nested/ADR-VIC-87-russian-orders-sums.md) |
| `companion/clothes.go` | The player's outfit that could not be seen is asked for again after 10 minutes, through `noteOutfitUnseen` | [ADR-VIC-79](adr/ADR-VIC-70-audit-fixes-russian-phone/nested/ADR-VIC-79-notices-lookups.md) |
| `companion/clothmatch.go` | Russian clothes words are read through `enClothes` | [ADR-VIC-87](adr/ADR-VIC-70-audit-fixes-russian-phone/nested/ADR-VIC-87-russian-orders-sums.md) |
| `companion/clothstyle.go` | `dressInStyle` and `dressOutfit` ask `youthStyle` first | [ADR-VIC-87](adr/ADR-VIC-70-audit-fixes-russian-phone/nested/ADR-VIC-87-russian-orders-sums.md) |
| `companion/combatstate.go` | Health is measured from 100 through `fightHealthLeft` | [ADR-VIC-93](adr/ADR-VIC-70-audit-fixes-russian-phone/nested/ADR-VIC-93-voice-mute-leftovers.md) |
| `companion/config.go` | `loadConfig` calls `repairChoices` before it checks `speaker_strictness`. Damaged settings are set aside and `config.json.bak` is used, saves run one at a time, copies share no map, and voice volume 0 stays | [ADR-VIC-36](adr/ADR-VIC-32-russian-followup/nested/ADR-VIC-36-russian-choice-repair.md), [ADR-VIC-77](adr/ADR-VIC-70-audit-fixes-russian-phone/nested/ADR-VIC-77-settings-engine-crashes.md) |
| `companion/convo.go` | `onVanillaSpeech` passes the placeholder text through `hudText`, and hands the reason a game line is dropped to `vanillaPend` and `logVanillaPlaceholder` | [ADR-VIC-53](adr/ADR-VIC-49-vise-load-russian-names/nested/ADR-VIC-53-subtitle-names-placeholders.md) |
| `companion/decorators.go` | Decorator callbacks stay on this PC, and `resolveActor` returns an `npcCopy` | [ADR-VIC-77](adr/ADR-VIC-70-audit-fixes-russian-phone/nested/ADR-VIC-77-settings-engine-crashes.md), [ADR-VIC-86](adr/ADR-VIC-70-audit-fixes-russian-phone/nested/ADR-VIC-86-lost-mixed-saves.md) |
| `companion/dialogue.go` | `selectTarget` and `extraAddressees` read Russian names through `latinNames`, the echo checks run before a line is recorded and pass over phone calls and mutters, the history block keeps its start between lines, `companionChimes` and `emoteTime` set who joins in and how long an emote plays, a turn cancelled while the model writes is not spoken, and a number a person gives in words or digits stays in the line and makes them a contact through `givesOwnNumber` | [ADR-VIC-75](adr/ADR-VIC-70-audit-fixes-russian-phone/nested/ADR-VIC-75-russian-dialogue-names.md), [ADR-VIC-89](adr/ADR-VIC-70-audit-fixes-russian-phone/nested/ADR-VIC-89-calls-dropped-as-echo.md), [ADR-VIC-97](adr/ADR-VIC-70-audit-fixes-russian-phone/nested/ADR-VIC-97-late-replies-mute-rest.md), [ADR-VIC-109](adr/ADR-VIC-70-audit-fixes-russian-phone/nested/ADR-VIC-109-spoken-phone-numbers.md) |
| `companion/doclog.go` | The session's settings log masks the DevBridge token | [ADR-VIC-77](adr/ADR-VIC-70-audit-fixes-russian-phone/nested/ADR-VIC-77-settings-engine-crashes.md) |
| `companion/dynamicbio.go` | A daily bio is stored through `withNPCIn` | [ADR-VIC-97](adr/ADR-VIC-70-audit-fixes-russian-phone/nested/ADR-VIC-97-late-replies-mute-rest.md) |
| `companion/embedswitch.go` | A malformed address is an error, and the old vector stays where the new provider fails | [ADR-VIC-77](adr/ADR-VIC-70-audit-fixes-russian-phone/nested/ADR-VIC-77-settings-engine-crashes.md), [ADR-VIC-93](adr/ADR-VIC-70-audit-fixes-russian-phone/nested/ADR-VIC-93-voice-mute-leftovers.md) |
| `companion/emotefix.go` | The time of the next check goes through `emoteCheckDue` | [ADR-VIC-93](adr/ADR-VIC-70-audit-fixes-russian-phone/nested/ADR-VIC-93-voice-mute-leftovers.md) |
| `companion/employees.go` | The store goes through `storeLoad` and `storeWrite`, a job puts no whole outfit and no `sexy` style on a person treated as under 18, and `noteJobOutfit` records the outfits jobs give | [ADR-VIC-86](adr/ADR-VIC-70-audit-fixes-russian-phone/nested/ADR-VIC-86-lost-mixed-saves.md), [ADR-VIC-92](adr/ADR-VIC-70-audit-fixes-russian-phone/nested/ADR-VIC-92-minor-outfits-russian-names.md) |
| `companion/errands.go` | A length of time is not read as a time of day, and a text goes through `npcTextLocal` | [ADR-VIC-78](adr/ADR-VIC-70-audit-fixes-russian-phone/nested/ADR-VIC-78-rides-visits-texts.md) |
| `companion/events.go` | `newAttack` decides whether an attack is a new one, and `recentEvents` adds the witness's own shared events | [ADR-VIC-78](adr/ADR-VIC-70-audit-fixes-russian-phone/nested/ADR-VIC-78-rides-visits-texts.md), [ADR-VIC-90](adr/ADR-VIC-70-audit-fixes-russian-phone/nested/ADR-VIC-90-remember-texts-meetings.md) |
| `companion/fightsum_test.go` | The test's health is above 100 | [ADR-VIC-79](adr/ADR-VIC-70-audit-fixes-russian-phone/nested/ADR-VIC-79-notices-lookups.md) |
| `companion/followup.go` | `replyAfter` stops waiting once the reply is written, also where the person chose to stay quiet | [ADR-VIC-75](adr/ADR-VIC-70-audit-fixes-russian-phone/nested/ADR-VIC-75-russian-dialogue-names.md) |
| `companion/framework_test.go` | The test waits for its profile request through `personaWritten` | [ADR-VIC-93](adr/ADR-VIC-70-audit-fixes-russian-phone/nested/ADR-VIC-93-voice-mute-leftovers.md) |
| `companion/friends.go` | Words match whole through `hasWholeWord` | [ADR-VIC-79](adr/ADR-VIC-70-audit-fixes-russian-phone/nested/ADR-VIC-79-notices-lookups.md) |
| `companion/game.go` | The key event handler calls `padTrack`, the status report handler calls `padReport`, and `sendGameSettings` calls `sendPauseLabel`. `lastModKeys` and `lastMuteIDs` are atomic | [ADR-VIC-19](adr/ADR-VIC-15-russian-ui-controller-bindings/nested/ADR-VIC-19-russian-dictionary-controller-ui.md), [ADR-VIC-39](adr/ADR-VIC-32-russian-followup/nested/ADR-VIC-39-russian-companion-phone-pad.md), [ADR-VIC-93](adr/ADR-VIC-70-audit-fixes-russian-phone/nested/ADR-VIC-93-voice-mute-leftovers.md) |
| `companion/gamemaster.go` | `companionAside` records a phone call as said to `phone` and a mutter as said to `self` | [ADR-VIC-78](adr/ADR-VIC-70-audit-fixes-russian-phone/nested/ADR-VIC-78-rides-visits-texts.md) |
| `companion/gamenames.go` | Capitalization calls `upFirst` | [ADR-VIC-18](adr/ADR-VIC-15-russian-ui-controller-bindings/nested/ADR-VIC-18-russian-text-companion.md) |
| `companion/gamesettings.go` | Each in-game settings row passes through `gsLocal` | [ADR-VIC-19](adr/ADR-VIC-15-russian-ui-controller-bindings/nested/ADR-VIC-19-russian-dictionary-controller-ui.md) |
| `companion/gameui.go` | `gameUIx` and `gameUIReq` cap a translated title and body with `uiText` again, and `gameUIx` translates choice answers with `tr`. A notice counts as a repeat only where every word of the shorter one is in the longer | [ADR-VIC-18](adr/ADR-VIC-15-russian-ui-controller-bindings/nested/ADR-VIC-18-russian-text-companion.md), [ADR-VIC-39](adr/ADR-VIC-32-russian-followup/nested/ADR-VIC-39-russian-companion-phone-pad.md), [ADR-VIC-79](adr/ADR-VIC-70-audit-fixes-russian-phone/nested/ADR-VIC-79-notices-lookups.md) |
| `companion/gemini.go` | A malformed address is an error | [ADR-VIC-77](adr/ADR-VIC-70-audit-fixes-russian-phone/nested/ADR-VIC-77-settings-engine-crashes.md) |
| `companion/goover.go` | A person is found by name or description, in English or Russian, through `pplLatin`, `pplCalled` and `pplDescribed` | [ADR-VIC-87](adr/ADR-VIC-70-audit-fixes-russian-phone/nested/ADR-VIC-87-russian-orders-sums.md), [ADR-VIC-92](adr/ADR-VIC-70-audit-fixes-russian-phone/nested/ADR-VIC-92-minor-outfits-russian-names.md) |
| `companion/guardrails.go` | `grWordRe` matches words in any script, and `tameFillers`, `plainThought` and `varyOpener` call `upFirst`. `repeatedTopicNote` finds words of any script | [ADR-VIC-18](adr/ADR-VIC-15-russian-ui-controller-bindings/nested/ADR-VIC-18-russian-text-companion.md), [ADR-VIC-75](adr/ADR-VIC-70-audit-fixes-russian-phone/nested/ADR-VIC-75-russian-dialogue-names.md) |
| `companion/hub.go` | `jobLabel` calls `upFirst` | [ADR-VIC-18](adr/ADR-VIC-15-russian-ui-controller-bindings/nested/ADR-VIC-18-russian-text-companion.md) |
| `companion/hudnotices.go` | The help notice caps its translated text with `uiText` again. A notice that was not shown is no repeat | [ADR-VIC-18](adr/ADR-VIC-15-russian-ui-controller-bindings/nested/ADR-VIC-18-russian-text-companion.md), [ADR-VIC-79](adr/ADR-VIC-70-audit-fixes-russian-phone/nested/ADR-VIC-79-notices-lookups.md) |
| `companion/i18n.go` | `translatable` needs a Latin letter, lookups go through `i18nGet`, `GET /api/i18n` overlays the dictionary, and `registerI18n` calls `registerForkRoutes`. `langNote` asks for item and clothes values in English and the diary in the chosen language, `POST /api/i18n/translate` answers with cached translations too, and a notice `alreadyRussian` accepts is not sent to the AI translator | [ADR-VIC-19](adr/ADR-VIC-15-russian-ui-controller-bindings/nested/ADR-VIC-19-russian-dictionary-controller-ui.md), [ADR-VIC-87](adr/ADR-VIC-70-audit-fixes-russian-phone/nested/ADR-VIC-87-russian-orders-sums.md), [ADR-VIC-93](adr/ADR-VIC-70-audit-fixes-russian-phone/nested/ADR-VIC-93-voice-mute-leftovers.md), [ADR-VIC-97](adr/ADR-VIC-70-audit-fixes-russian-phone/nested/ADR-VIC-97-late-replies-mute-rest.md) |
| `companion/intel_crime.go` | The store goes through `storeLoad` and `storeWrite`, one `ago` in an age, and `useCopKill` uses a story up only when it starts | [ADR-VIC-86](adr/ADR-VIC-70-audit-fixes-russian-phone/nested/ADR-VIC-86-lost-mixed-saves.md) |
| `companion/jinja.go` | `jValue` copies maps and lists, so rendering a trigger does not change the event | [ADR-VIC-77](adr/ADR-VIC-70-audit-fixes-russian-phone/nested/ADR-VIC-77-settings-engine-crashes.md) |
| `companion/jobfit.go` | Short job words match whole through `holdsJobWord` | [ADR-VIC-93](adr/ADR-VIC-70-audit-fixes-russian-phone/nested/ADR-VIC-93-voice-mute-leftovers.md) |
| `companion/knowledge.go` | The store goes through `storeLoad` and `storeWrite`, and Russian words find entries through `loreContext` | [ADR-VIC-86](adr/ADR-VIC-70-audit-fixes-russian-phone/nested/ADR-VIC-86-lost-mixed-saves.md) |
| `companion/later.go` | Russian times are read through `ruWhen`, and a plan becomes a shared event | [ADR-VIC-87](adr/ADR-VIC-70-audit-fixes-russian-phone/nested/ADR-VIC-87-russian-orders-sums.md), [ADR-VIC-90](adr/ADR-VIC-70-audit-fixes-russian-phone/nested/ADR-VIC-90-remember-texts-meetings.md) |
| `companion/llm.go` | `pruneCallLogs` runs at start, a malformed address is an error, and `stripThinking` drops the text before a lone closing thinking tag | [ADR-VIC-77](adr/ADR-VIC-70-audit-fixes-russian-phone/nested/ADR-VIC-77-settings-engine-crashes.md) |
| `companion/llw/leonida_living_world.py` | Marker, promise and place matching and the notices work in Russian, and loudness is judged from the time the player spoke | [ADR-VIC-78](adr/ADR-VIC-70-audit-fixes-russian-phone/nested/ADR-VIC-78-rides-visits-texts.md), [ADR-VIC-93](adr/ADR-VIC-70-audit-fixes-russian-phone/nested/ADR-VIC-93-voice-mute-leftovers.md) |
| `companion/location.go` | One nearest place is found in one pass by `closestPlace`, and `streetsSeen` reads the settings through `C()` | [ADR-VIC-79](adr/ADR-VIC-70-audit-fixes-russian-phone/nested/ADR-VIC-79-notices-lookups.md), [ADR-VIC-93](adr/ADR-VIC-70-audit-fixes-russian-phone/nested/ADR-VIC-93-voice-mute-leftovers.md) |
| `companion/looks.go` | `recordLiveCar` accepts a person without a car, and `outfitFor` passes over a job's outfit for a person treated as under 18 | [ADR-VIC-79](adr/ADR-VIC-70-audit-fixes-russian-phone/nested/ADR-VIC-79-notices-lookups.md), [ADR-VIC-92](adr/ADR-VIC-70-audit-fixes-russian-phone/nested/ADR-VIC-92-minor-outfits-russian-names.md) |
| `companion/mapicons.go` | `meetupIcons` cuts with `cutBytes` | [ADR-VIC-18](adr/ADR-VIC-15-russian-ui-controller-bindings/nested/ADR-VIC-18-russian-text-companion.md) |
| `companion/meetblips.go` | `placeMeetBlip` passes the blip label through `hudText` | [ADR-VIC-39](adr/ADR-VIC-32-russian-followup/nested/ADR-VIC-39-russian-companion-phone-pad.md) |
| `companion/meetup.go` | The store goes through `storeLoad` and `storeWrite` | [ADR-VIC-86](adr/ADR-VIC-70-audit-fixes-russian-phone/nested/ADR-VIC-86-lost-mixed-saves.md) |
| `companion/memory.go` | `tokenRe` matches words in any script, one-letter words are counted in runes, and `loadMemories` calls `reembedLocal`. The store goes through `storeRead` and `storeWrite`, `runReembed` runs, memories match by `matchTokens`, and a memory made for another chain is dropped | [ADR-VIC-18](adr/ADR-VIC-15-russian-ui-controller-bindings/nested/ADR-VIC-18-russian-text-companion.md), [ADR-VIC-86](adr/ADR-VIC-70-audit-fixes-russian-phone/nested/ADR-VIC-86-lost-mixed-saves.md) |
| `companion/metadata.go` | A number that is not finite is refused | [ADR-VIC-86](adr/ADR-VIC-70-audit-fixes-russian-phone/nested/ADR-VIC-86-lost-mixed-saves.md) |
| `companion/mygroup.go` | Group members are found by their Russian names through `latinNames` | [ADR-VIC-75](adr/ADR-VIC-70-audit-fixes-russian-phone/nested/ADR-VIC-75-russian-dialogue-names.md) |
| `companion/names.go` | `cleanNamePart` cuts with `cutBytes` | [ADR-VIC-18](adr/ADR-VIC-15-russian-ui-controller-bindings/nested/ADR-VIC-18-russian-text-companion.md) |
| `companion/namesknown.go` | Names in a line are read through `latinNames` and `ruNamesSelf` | [ADR-VIC-75](adr/ADR-VIC-70-audit-fixes-russian-phone/nested/ADR-VIC-75-russian-dialogue-names.md) |
| `companion/namesnpc.go` | Names in a line are read through `latinNames` | [ADR-VIC-75](adr/ADR-VIC-70-audit-fixes-russian-phone/nested/ADR-VIC-75-russian-dialogue-names.md) |
| `companion/nativeui.go` | Menu rows, settings rows and `BLIP` labels pass through `hudText`, and `promptLabel` calls `talkLabel` | [ADR-VIC-19](adr/ADR-VIC-15-russian-ui-controller-bindings/nested/ADR-VIC-19-russian-dictionary-controller-ui.md), [ADR-VIC-39](adr/ADR-VIC-32-russian-followup/nested/ADR-VIC-39-russian-companion-phone-pad.md) |
| `companion/nicknames.go` | A nickname's length counts characters, and `GiveNickname` reads Russian names through `pplLatin` and `pplInCase` | [ADR-VIC-75](adr/ADR-VIC-70-audit-fixes-russian-phone/nested/ADR-VIC-75-russian-dialogue-names.md), [ADR-VIC-94](adr/ADR-VIC-70-audit-fixes-russian-phone/nested/ADR-VIC-94-russian-names-clothing.md) |
| `companion/npcmanage.go` | `showCtxGroup` passes the heading and the choices through `hudText` | [ADR-VIC-39](adr/ADR-VIC-32-russian-followup/nested/ADR-VIC-39-russian-companion-phone-pad.md) |
| `companion/npcs.go` | Copies of a person come from `npcCopy`, the store goes through `storeRead` and `storeWrite`, and `loadNPCStoreLocked` loads people while the caller holds the lock | [ADR-VIC-86](adr/ADR-VIC-70-audit-fixes-russian-phone/nested/ADR-VIC-86-lost-mixed-saves.md), [ADR-VIC-97](adr/ADR-VIC-70-audit-fixes-russian-phone/nested/ADR-VIC-97-late-replies-mute-rest.md) |
| `companion/ordeal.go` | One `ago` in an age | [ADR-VIC-93](adr/ADR-VIC-70-audit-fixes-russian-phone/nested/ADR-VIC-93-voice-mute-leftovers.md) |
| `companion/outfitjudge.go` | `youthStyle` is asked, and the change is made before it is spoken of for a person treated as under 18 | [ADR-VIC-87](adr/ADR-VIC-70-audit-fixes-russian-phone/nested/ADR-VIC-87-russian-orders-sums.md) |
| `companion/outfits.go` | `clothSet` asks `youthClothesOK` and `youthPutBack`, clothes match by whole words, in Russian through `enClothes`, and a clothing request reads Russian names through `pplLatin` | [ADR-VIC-87](adr/ADR-VIC-70-audit-fixes-russian-phone/nested/ADR-VIC-87-russian-orders-sums.md), [ADR-VIC-94](adr/ADR-VIC-70-audit-fixes-russian-phone/nested/ADR-VIC-94-russian-names-clothing.md) |
| `companion/overflow.go` | A companion who gets no seat is released through `ofReleaseAll` | [ADR-VIC-78](adr/ADR-VIC-70-audit-fixes-russian-phone/nested/ADR-VIC-78-rides-visits-texts.md) |
| `companion/overlay_windows.go` | `ovSurface.text` splits, places and colours runs through `ovSplit`, `ovPlace` and `ovPieceRGB`, and draws a name run twice for its bold look. The reason that hides the window is logged through `ovNoteHide`, and a resize frees all three font sets | [ADR-VIC-53](adr/ADR-VIC-49-vise-load-russian-names/nested/ADR-VIC-53-subtitle-names-placeholders.md), [ADR-VIC-73](adr/ADR-VIC-70-audit-fixes-russian-phone/nested/ADR-VIC-73-phone-hint-overlay-log.md) |
| `companion/pedtype.go` | `modelCategory` looks a model up directly | [ADR-VIC-79](adr/ADR-VIC-70-audit-fixes-russian-phone/nested/ADR-VIC-79-notices-lookups.md) |
| `companion/persist.go` | `switchChain` saves, swaps and loads all stores under their locks, a new person takes a free key from `nextFreeVN` and keeps their romance and debts, and late replies are dropped | [ADR-VIC-86](adr/ADR-VIC-70-audit-fixes-russian-phone/nested/ADR-VIC-86-lost-mixed-saves.md), [ADR-VIC-93](adr/ADR-VIC-70-audit-fixes-russian-phone/nested/ADR-VIC-93-voice-mute-leftovers.md), [ADR-VIC-97](adr/ADR-VIC-70-audit-fixes-russian-phone/nested/ADR-VIC-97-late-replies-mute-rest.md) |
| `companion/phone.go` | `msgStamp` takes its clock format from `stampClock`. The store goes through `storeLoad` and `storeWrite`, one `ago` in an age, texts and meetings go through `emitShared`, and `withGameChars` puts the story characters who gave their number among the contacts, without meetings, visits and rides | [ADR-VIC-39](adr/ADR-VIC-32-russian-followup/nested/ADR-VIC-39-russian-companion-phone-pad.md), [ADR-VIC-86](adr/ADR-VIC-70-audit-fixes-russian-phone/nested/ADR-VIC-86-lost-mixed-saves.md), [ADR-VIC-90](adr/ADR-VIC-70-audit-fixes-russian-phone/nested/ADR-VIC-90-remember-texts-meetings.md), [ADR-VIC-109](adr/ADR-VIC-70-audit-fixes-russian-phone/nested/ADR-VIC-109-spoken-phone-numbers.md) |
| `companion/phoneapp.go` | The phone view's contact rows, items and header pass through `phoneRowName`, `phoneSub`, `pvLocal`, `phoneHint` and `tr`, a conversation gets `suggestItems`, a contact item carries the typing flag, `appStatus` reports `hud`, and the status log line calls `phoneState` | [ADR-VIC-39](adr/ADR-VIC-32-russian-followup/nested/ADR-VIC-39-russian-companion-phone-pad.md) |
| `companion/phonegroupsui.go` | Group and number pages pass their labels through `hudText` and their hints through `phoneHint` | [ADR-VIC-39](adr/ADR-VIC-32-russian-followup/nested/ADR-VIC-39-russian-companion-phone-pad.md) |
| `companion/phoneui.go` | A contact's last message in the phone list is marked with `hudRaw`, and the standalone phone's rows, hints, header and messages pass through `phoneRowName`, `phoneSub`, `phoneHint`, `phoneMsgText`, `hudText` and `drawSuggestions` | [ADR-VIC-19](adr/ADR-VIC-15-russian-ui-controller-bindings/nested/ADR-VIC-19-russian-dictionary-controller-ui.md), [ADR-VIC-39](adr/ADR-VIC-32-russian-followup/nested/ADR-VIC-39-russian-companion-phone-pad.md) |
| `companion/playerbio.go` | `playerBioFor` calls `upFirst` | [ADR-VIC-18](adr/ADR-VIC-15-russian-ui-controller-bindings/nested/ADR-VIC-18-russian-text-companion.md) |
| `companion/playerstate.go` | A word's length counts characters | [ADR-VIC-75](adr/ADR-VIC-70-audit-fixes-russian-phone/nested/ADR-VIC-75-russian-dialogue-names.md) |
| `companion/plugin_agency.go` | The stores go through `storeLoad` and `storeWrite`, a suggestion made during a check stays, and a late reply is dropped | [ADR-VIC-86](adr/ADR-VIC-70-audit-fixes-russian-phone/nested/ADR-VIC-86-lost-mixed-saves.md), [ADR-VIC-93](adr/ADR-VIC-70-audit-fixes-russian-phone/nested/ADR-VIC-93-voice-mute-leftovers.md) |
| `companion/plugin_fightsum.go` | `fsAccount` calls `upFirst` in two places. Health is measured through `fightHealthLeft`, and one `ago` in an age | [ADR-VIC-18](adr/ADR-VIC-15-russian-ui-controller-bindings/nested/ADR-VIC-18-russian-text-companion.md), [ADR-VIC-79](adr/ADR-VIC-70-audit-fixes-russian-phone/nested/ADR-VIC-79-notices-lookups.md), [ADR-VIC-93](adr/ADR-VIC-70-audit-fixes-russian-phone/nested/ADR-VIC-93-voice-mute-leftovers.md) |
| `companion/plugin_hearts.go` | The store goes through `storeLoad` and `storeWrite` | [ADR-VIC-86](adr/ADR-VIC-70-audit-fixes-russian-phone/nested/ADR-VIC-86-lost-mixed-saves.md) |
| `companion/plugin_intel.go` | One `ago` in an age | [ADR-VIC-93](adr/ADR-VIC-70-audit-fixes-russian-phone/nested/ADR-VIC-93-voice-mute-leftovers.md) |
| `companion/plugin_kidnap.go` | One `ago` in an age | [ADR-VIC-93](adr/ADR-VIC-70-audit-fixes-russian-phone/nested/ADR-VIC-93-voice-mute-leftovers.md) |
| `companion/plugin_sever.go` | The store goes through `storeLoad` and `storeWrite`, and `debtAmount` reads a sum with words | [ADR-VIC-86](adr/ADR-VIC-70-audit-fixes-russian-phone/nested/ADR-VIC-86-lost-mixed-saves.md) |
| `companion/pluginhub.go` | `val` reads a plugin's setting under the settings lock | [ADR-VIC-77](adr/ADR-VIC-70-audit-fixes-russian-phone/nested/ADR-VIC-77-settings-engine-crashes.md) |
| `companion/qwen3tts.go` | The words of a voice's recording come from `referenceText` | [ADR-VIC-76](adr/ADR-VIC-70-audit-fixes-russian-phone/nested/ADR-VIC-76-russian-speech-voices.md) |
| `companion/rapport.go` | The introduction check calls `introducesSelf` | [ADR-VIC-18](adr/ADR-VIC-15-russian-ui-controller-bindings/nested/ADR-VIC-18-russian-text-companion.md) |
| `companion/relations.go` | The store goes through `storeLoad` and `storeWrite`, `dropStrangerRelations` runs at load, and `self` and `phone` get no relation | [ADR-VIC-86](adr/ADR-VIC-70-audit-fixes-russian-phone/nested/ADR-VIC-86-lost-mixed-saves.md), [ADR-VIC-93](adr/ADR-VIC-70-audit-fixes-russian-phone/nested/ADR-VIC-93-voice-mute-leftovers.md) |
| `companion/repeats.go` | A word's length counts characters | [ADR-VIC-75](adr/ADR-VIC-70-audit-fixes-russian-phone/nested/ADR-VIC-75-russian-dialogue-names.md) |
| `companion/ride.go` | A destination changes only when the player moves the marker, a driver waits within 120 m, the ride's fields are read under its lock, and a ride that was called off says nothing more | [ADR-VIC-78](adr/ADR-VIC-70-audit-fixes-russian-phone/nested/ADR-VIC-78-rides-visits-texts.md), [ADR-VIC-93](adr/ADR-VIC-70-audit-fixes-russian-phone/nested/ADR-VIC-93-voice-mute-leftovers.md), [ADR-VIC-97](adr/ADR-VIC-70-audit-fixes-russian-phone/nested/ADR-VIC-97-late-replies-mute-rest.md) |
| `companion/sapi_windows.go` | Each Windows voice carries its language, and the pool is chosen through `sapiOfLang` | [ADR-VIC-76](adr/ADR-VIC-70-audit-fixes-russian-phone/nested/ADR-VIC-76-russian-speech-voices.md) |
| `companion/schedule.go` | A usual day that failed is asked for again after 10 minutes, through `schedNoteFailure` | [ADR-VIC-79](adr/ADR-VIC-70-audit-fixes-russian-phone/nested/ADR-VIC-79-notices-lookups.md) |
| `companion/schema.go` | The lifetimes of texts and of planned and started meetings are given in minutes | [ADR-VIC-79](adr/ADR-VIC-70-audit-fixes-russian-phone/nested/ADR-VIC-79-notices-lookups.md) |
| `companion/sexual.go` | Words match whole through `hasWholeWord` | [ADR-VIC-79](adr/ADR-VIC-70-audit-fixes-russian-phone/nested/ADR-VIC-79-notices-lookups.md) |
| `companion/social.go` | Words match whole through `hasWholeWord` | [ADR-VIC-79](adr/ADR-VIC-70-audit-fixes-russian-phone/nested/ADR-VIC-79-notices-lookups.md) |
| `companion/speech.go` | The time of the last AI speech has a lock, a missing voice is logged once, `lineVolume` keeps volume 0 silent, and no recorded game line plays then | [ADR-VIC-76](adr/ADR-VIC-70-audit-fixes-russian-phone/nested/ADR-VIC-76-russian-speech-voices.md), [ADR-VIC-93](adr/ADR-VIC-70-audit-fixes-russian-phone/nested/ADR-VIC-93-voice-mute-leftovers.md), [ADR-VIC-97](adr/ADR-VIC-70-audit-fixes-russian-phone/nested/ADR-VIC-97-late-replies-mute-rest.md) |
| `companion/stt.go` | The recognizer gets the clip's language, English for game lines, its prompt comes from `hintPrompt`, and a malformed address is an error | [ADR-VIC-76](adr/ADR-VIC-70-audit-fixes-russian-phone/nested/ADR-VIC-76-russian-speech-voices.md) |
| `companion/traits.go` | Traits change only after an answer that was read, `trtKeepMoved` keeps a trait the player moved, and the key checked is that of the role that writes them | [ADR-VIC-91](adr/ADR-VIC-70-audit-fixes-russian-phone/nested/ADR-VIC-91-dashboard-saves-refreshes.md), [ADR-VIC-95](adr/ADR-VIC-70-audit-fixes-russian-phone/nested/ADR-VIC-95-dashboard-wizard-voices.md) |
| `companion/translator_api.go` | An empty list of people is `[]` | [ADR-VIC-91](adr/ADR-VIC-70-audit-fixes-russian-phone/nested/ADR-VIC-91-dashboard-saves-refreshes.md) |
| `companion/triggers.go` | The length of a trigger's text counts characters | [ADR-VIC-75](adr/ADR-VIC-70-audit-fixes-russian-phone/nested/ADR-VIC-75-russian-dialogue-names.md) |
| `companion/tts.go` | The fallback voice comes from `windowsSay` or `pocketSay`, which know the line's language, and a malformed address is an error | [ADR-VIC-76](adr/ADR-VIC-70-audit-fixes-russian-phone/nested/ADR-VIC-76-russian-speech-voices.md) |
| `companion/ui.go` | HUD text passes through `hudText`, wrapped speech is marked with `hudRaw`, `keyIs` and `keyName` hand controller bindings to `padIs` and `padName`, `render` calls `hudRawFrame`, opening and closing the phone call `phoneCtl` and `phoneCtlOff`, the tile keeps an open phone, and `uiKey` hands phone keys to `dictateKey` and `forkPhoneKey`, a subtitle carries its speaker label from `speakerLabel`, and `render` sends a bottom subtitle's first line as one item with the name run through `textRawS`. Russian beats and stressed words go through `ruBeat` and `ruStress`, the voice row lists Pocket-TTS and Qwen3-TTS, and the volume row goes down to 0 | [ADR-VIC-19](adr/ADR-VIC-15-russian-ui-controller-bindings/nested/ADR-VIC-19-russian-dictionary-controller-ui.md), [ADR-VIC-39](adr/ADR-VIC-32-russian-followup/nested/ADR-VIC-39-russian-companion-phone-pad.md), [ADR-VIC-53](adr/ADR-VIC-49-vise-load-russian-names/nested/ADR-VIC-53-subtitle-names-placeholders.md), [ADR-VIC-75](adr/ADR-VIC-70-audit-fixes-russian-phone/nested/ADR-VIC-75-russian-dialogue-names.md), [ADR-VIC-93](adr/ADR-VIC-70-audit-fixes-russian-phone/nested/ADR-VIC-93-voice-mute-leftovers.md) |
| `companion/vanilla.go` | `vanillaUnheard` and `logVanillaPlaceholder` take the reason a game line was dropped, the log line ends with it, and `vanillaWords`, `vanillaTextWhy`, `vanillaCheckWhy` and `vanillaClipWhy` find it. `gameLineWords` transcribes a game line, `localGameSlot` and `slotTakenWhy` keep local Whisper to one, and `ruJunk` finds Russian junk phrases | [ADR-VIC-53](adr/ADR-VIC-49-vise-load-russian-names/nested/ADR-VIC-53-subtitle-names-placeholders.md), [ADR-VIC-76](adr/ADR-VIC-70-audit-fixes-russian-phone/nested/ADR-VIC-76-russian-speech-voices.md) |
| `companion/viperbus.go` | VIper mods are found from the companion's folder too, and `lastModKeys` is atomic | [ADR-VIC-79](adr/ADR-VIC-70-audit-fixes-russian-phone/nested/ADR-VIC-79-notices-lookups.md), [ADR-VIC-93](adr/ADR-VIC-70-audit-fixes-russian-phone/nested/ADR-VIC-93-voice-mute-leftovers.md) |
| `companion/visit.go` | A visit ends five minutes after its target is gone, texts go through `npcTextLocal`, and a visitor on the way answers lines to a group | [ADR-VIC-78](adr/ADR-VIC-70-audit-fixes-russian-phone/nested/ADR-VIC-78-rides-visits-texts.md) |
| `companion/voiceaccount.go` | A malformed address is an error | [ADR-VIC-77](adr/ADR-VIC-70-audit-fixes-russian-phone/nested/ADR-VIC-77-settings-engine-crashes.md) |
| `companion/voicedesign.go` | A designed voice gets the chosen language and its preview text, and a malformed address is an error | [ADR-VIC-76](adr/ADR-VIC-70-audit-fixes-russian-phone/nested/ADR-VIC-76-russian-speech-voices.md) |
| `companion/voices.go` | `harvestEnd` takes its checks from `vanillaTextWhy` and `vanillaClipWhy` and passes their reason to `vanillaUnheard`. A lower sample rate goes through `downsample`, a cloned voice gets the language of its recording, and the time of the last AI speech has a lock | [ADR-VIC-53](adr/ADR-VIC-49-vise-load-russian-names/nested/ADR-VIC-53-subtitle-names-placeholders.md), [ADR-VIC-76](adr/ADR-VIC-70-audit-fixes-russian-phone/nested/ADR-VIC-76-russian-speech-voices.md) |
| `companion/voicesample.go` | `maySampleNow` decides whether a person may be asked for a voice sample | [ADR-VIC-76](adr/ADR-VIC-70-audit-fixes-russian-phone/nested/ADR-VIC-76-russian-speech-voices.md), [ADR-VIC-97](adr/ADR-VIC-70-audit-fixes-russian-phone/nested/ADR-VIC-97-late-replies-mute-rest.md) |
| `companion/weapongive.go` | The store goes through `storeLoad` and `storeWrite` | [ADR-VIC-86](adr/ADR-VIC-70-audit-fixes-russian-phone/nested/ADR-VIC-86-lost-mixed-saves.md) |
| `companion/web/API.md` | The page states what the program does | [ADR-VIC-95](adr/ADR-VIC-70-audit-fixes-russian-phone/nested/ADR-VIC-95-dashboard-wizard-voices.md) |
| `companion/web/index.html` | The last lines load `fork_pad.js` and `fork_i18n_ext.js`, and the phone app's status line says when the game phone is put away. The last lines also load `fork_dashboard.js` and `fork_panels.js`, the phone status line says what the tile and the HUD need, and names are escaped, voice volume 0 and saved choices are kept, and voice windows and status displays call the two scripts | [ADR-VIC-19](adr/ADR-VIC-15-russian-ui-controller-bindings/nested/ADR-VIC-19-russian-dictionary-controller-ui.md), [ADR-VIC-39](adr/ADR-VIC-32-russian-followup/nested/ADR-VIC-39-russian-companion-phone-pad.md), [ADR-VIC-73](adr/ADR-VIC-70-audit-fixes-russian-phone/nested/ADR-VIC-73-phone-hint-overlay-log.md), [ADR-VIC-91](adr/ADR-VIC-70-audit-fixes-russian-phone/nested/ADR-VIC-91-dashboard-saves-refreshes.md), [ADR-VIC-95](adr/ADR-VIC-70-audit-fixes-russian-phone/nested/ADR-VIC-95-dashboard-wizard-voices.md) |
| `companion/web.go` | `runWeb` wraps the dashboard handler in `forkWebGuard` and `forkChoices`. A saved bio keeps the parts the request leaves out, whole-number settings are rounded, a refused settings request stores nothing, the event stream opens at once, and the DevBridge token is masked | [ADR-VIC-6](adr/ADR-VIC-1-fork-setup-origin-guard/nested/ADR-VIC-6-dashboard-origin-guard.md), [ADR-VIC-36](adr/ADR-VIC-32-russian-followup/nested/ADR-VIC-36-russian-choice-repair.md), [ADR-VIC-91](adr/ADR-VIC-70-audit-fixes-russian-phone/nested/ADR-VIC-91-dashboard-saves-refreshes.md), [ADR-VIC-95](adr/ADR-VIC-70-audit-fixes-russian-phone/nested/ADR-VIC-95-dashboard-wizard-voices.md), [ADR-VIC-97](adr/ADR-VIC-70-audit-fixes-russian-phone/nested/ADR-VIC-97-late-replies-mute-rest.md) |
| `companion/web2.go` | `GET /api/fw/memory` gives an empty list of people or of knowledge as `[]` | [ADR-VIC-97](adr/ADR-VIC-70-audit-fixes-russian-phone/nested/ADR-VIC-97-late-replies-mute-rest.md) |
| `companion/web3.go` | A description that comes after a chain switch gets HTTP 409 | [ADR-VIC-97](adr/ADR-VIC-70-audit-fixes-russian-phone/nested/ADR-VIC-97-late-replies-mute-rest.md) |
| `companion/yaml.go` | A flow list or map the parser cannot read is an error | [ADR-VIC-77](adr/ADR-VIC-70-audit-fixes-russian-phone/nested/ADR-VIC-77-settings-engine-crashes.md) |
| `docs/API.md` | The copy of `companion/web/API.md` that `build.sh` writes | [ADR-VIC-95](adr/ADR-VIC-70-audit-fixes-russian-phone/nested/ADR-VIC-95-dashboard-wizard-voices.md) |
| `package/INSTALL.txt` | Names the fonts folder `scripts\vicenet_fonts` and the files `scripts\lib\vicenet_fork_*` among what uninstalling removes | [ADR-VIC-79](adr/ADR-VIC-70-audit-fixes-russian-phone/nested/ADR-VIC-79-notices-lookups.md), [ADR-VIC-101](adr/ADR-VIC-70-audit-fixes-russian-phone/nested/ADR-VIC-101-phone-tile-cyrillic.md) |
| `package/install.bat` | Copies `vicenet_fork_*` to VISE's `scripts\lib` | [ADR-VIC-101](adr/ADR-VIC-70-audit-fixes-russian-phone/nested/ADR-VIC-101-phone-tile-cyrillic.md) |
| `package/uninstall.bat` | Removes the fonts folder `scripts\vicenet_fonts` and the files `scripts\lib\vicenet_fork_*` | [ADR-VIC-79](adr/ADR-VIC-70-audit-fixes-russian-phone/nested/ADR-VIC-79-notices-lookups.md), [ADR-VIC-101](adr/ADR-VIC-70-audit-fixes-russian-phone/nested/ADR-VIC-101-phone-tile-cyrillic.md) |
| `plugin/defs/user32.def` | Imports `ToUnicodeEx` and `GetKeyboardLayout` | [ADR-VIC-17](adr/ADR-VIC-15-russian-ui-controller-bindings/nested/ADR-VIC-17-plugin-cyrillic-pad-input.md) |
| `plugin/scripts/vicenet_phone_screen.luau` | Draws through `vicenet_fork_text` in place of `ui_kit_draw`, lays a page out from `Draw.view`, and takes a contact's initial from `Draw.initial` | [ADR-VIC-101](adr/ADR-VIC-70-audit-fixes-russian-phone/nested/ADR-VIC-101-phone-tile-cyrillic.md) |
| `plugin/shim/windows.h` | Declares `ToUnicodeEx` and `GetKeyboardLayout` | [ADR-VIC-17](adr/ADR-VIC-15-russian-ui-controller-bindings/nested/ADR-VIC-17-plugin-cyrillic-pad-input.md) |
| `plugin/src/vicenet.cpp` | The HUD font fallback, the game window's keyboard layout, and controller buttons through the `vicenet_pad` event, `vicenet_ru.ttf` and the Luau recoding into it, the pause row's translated label, registered again while the pause menu is closed, the ui_kit word swap, the phone's `typing...` colour, suggestion rows and game-phone switch-off, the PS button and the touchpad, a 64,000-byte apps script buffer, the Cyrillic map and character-safe `fit` and `tail` built without the `utf8` library, and the Luau HUD's subtitle name run. The phone tile draws without `on_hud`, the text box passes layout keys and old key releases to Windows, a deleted person's handles are cleared, `calm_down`, boarding order, wanted groups and passers-by's reactions are fixed, map-icon words and notices follow the language, `ucut` cuts map-icon labels between letters, and animation sets, car models, collision flags and outfit collections are released once | [ADR-VIC-17](adr/ADR-VIC-15-russian-ui-controller-bindings/nested/ADR-VIC-17-plugin-cyrillic-pad-input.md), [ADR-VIC-37](adr/ADR-VIC-32-russian-followup/nested/ADR-VIC-37-russian-plugin-font-pause.md), [ADR-VIC-51](adr/ADR-VIC-49-vise-load-russian-names/nested/ADR-VIC-51-vise-utf8-name-runs.md), [ADR-VIC-58](adr/ADR-VIC-58-sync-upstream-2193/ADR-VIC-58-sync-upstream-2193.md), [ADR-VIC-74](adr/ADR-VIC-70-audit-fixes-russian-phone/nested/ADR-VIC-74-phone-tile-plugin.md) |
| `tools/controller_ptt.py` | Waits 30 seconds for a transcription and shows a repeated caption once | [ADR-VIC-79](adr/ADR-VIC-70-audit-fixes-russian-phone/nested/ADR-VIC-79-notices-lookups.md) |
| `tools/pocket_tts_sync/vicenet_sync.py` | Waits 30 seconds for a transcription and accepts words of any script | [ADR-VIC-79](adr/ADR-VIC-70-audit-fixes-russian-phone/nested/ADR-VIC-79-notices-lookups.md) |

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
| Names | A map icon's name is cut between letters to at most 47 bytes in `COMPNAME` and 63 in `VBLIP`. The companion sends no name form there. |
| Game lines | A `speech-to-text error` reason holds the error text as `transcribe` returns it. |
| Luau load check | The stub `vise` table accepts writes, where VISE's is read-only. |
| Luau load check | Top-level branches that need `ui_kit` or `phone_app` from `scripts\lib` are not run, since the stub `require` raises an error. |
| Luau load check | `fork_luau_load_test.sh` replaces three exact lines of `plugin/src/vicenet.cpp`: the `RMAP` fill loop, `local i = #s` and `local function isCont(s, i)`. A change to any of them stops the test until it is updated. |
| Names | A person is found by a Russian name only once the name form is in the cache. Where two people nearby share a Cyrillic word, the first one listed is taken. |
| Records | The message of commit `cde14df` says the placeholders are 473 dictionary keys. They are 470: 485 keys, 484 descriptions, 470 after digits fold to `#`. |
| Text heuristics | The fillers, vocatives and openers in `guardrails.go`, `affirmThirdRe`, `placeWordRe` and `styleWordRe` have no Russian forms. |
| Text heuristics | Like the English ones, the Russian forms match wrongly on lines such as `Дам адрес: дом 400`, counted as a payment, and `Зови меня когда понадобится`, counted as an introduction. |
| Text heuristics | An emote with no punctuation before it that is not on the list of known ones is read aloud. |
| Text heuristics | A debt written as `1.250 million` is read as 0, and `300 500` as one number. |
| Text heuristics | The Living World reads a general word such as `bar` as the fitting place with the shortest name. |
| Phone numbers | A number said in words makes the person a contact with the number ViceNet made for them. A number of 7 or 10 digits written in digits becomes theirs unless someone else has it. |
| Phone numbers | A person who says their number while the model also gives them another action does not become a contact. |
| Phone numbers | A line that gives a number and also declines something, such as `сегодня не могу`, makes nobody a contact. |
| Phone numbers | A story character is a contact only where the game sends their character hash. |
| Languages | ViceNet's fixed texts have reviewed translations in Russian only. In other languages they stay English until the AI translator has answered. |
| Memories | Re-embedding makes at most 60 requests a minute, so with more than 600 memories waiting, or a provider that keeps failing, it takes longer than 10 minutes. |
| Saves | `addHistory` and `bumpRelation` do not check whether the save chain changed since the reply was asked for. |
| Rides and visits | A visit also ends when the visited person is out of the game's picture for five minutes because the player is far away. |
| Plugin | The plugin's own notices are English until the companion has connected. |
| Plugin | Shift and Ctrl still reach the game while the player types in a ViceNet text box. |
| Plugin | Where more than 64 uses of animation sets are held at once, none is released until the game restarts. |
| HUD translation | A HUD row built at runtime stays English where no template in the reviewed dictionary matches it. |
| HUD translation | A fixed HUD string equal to a speech line drawn in the same HUD frame stays English in that frame. |
| HUD translation | The `Allow? ` label's width is measured on the English text in `ask.go`. |
| HUD translation | The in-game settings' select values, such as `auto`, `bottom` and `walk`, have no dictionary entries. |
| HUD translation | `Run` has one translation, `Бег`, for both the walking pace and the dashboard's button that runs an action. |
| Dashboard translation | Memories and bios on `#memory` and `#npc` are machine-translated for display only, the stored text stays English, and one over 600 bytes shows in English. |
| Dashboard translation | Scene descriptions and event rows go to the AI translator, which the provider may charge for. `FORK_SEND_SCENES` in `companion/web/fork_i18n_ext.js` turns this off. |
| Dashboard translation | The generated API reference text on `#apidoc` stays English. |
| Dashboard translation | A `confirm` or `prompt` text is looked up only in the dictionary the page has loaded, so one with a name in it stays English. |
| Dashboard | A plugin's number limits are enforced by the page only, not by `POST /api/fw/plugins/{id}`. |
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
| Phone | On the game phone's screen, letters of other scripts and Cyrillic letters outside the Russian alphabet, such as `і` and `ї`, show as `?`. |
| Phone | On the game phone's screen, Russian letters are Roboto and Latin letters are the game's own font. |
| Phone | Where VISE refuses the letter picture, the game phone's screen shows Russian text in Latin letters, and `vise.log` gets `ViceNet phone: no Cyrillic letters: <reason>`. |
| Tests | `TestRolesAndMigration` fails under `go test -count=2`, on `main` too. |

## Documentation

The index of `docs/` is [README.md](README.md).
