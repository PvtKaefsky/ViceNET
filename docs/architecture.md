# Architecture

## C4 diagram

```mermaid
C4Context
  title ViceNET context
  Person(player, "Player", "plays GTA VI story mode and configures ViceNET on the dashboard")
  System_Ext(game, "GTA VI with VISE", "loads the ViceNet.asi plugin")
  System(vicenet, "ViceNET", "in-game plugin and Go companion: NPC dialogue, memory, voices and actions")
  System_Ext(providers, "LLM, TTS and STT providers", "services the player configures")
  System_Ext(mods, "External mods", "processes that call the HTTP API without an Origin header")
  Rel(player, game, "plays")
  Rel(game, vicenet, "runs the plugin, which talks to the companion over a named pipe")
  Rel(player, vicenet, "configures through the dashboard on 127.0.0.1")
  Rel(vicenet, providers, "sends prompts and audio to")
  Rel(mods, vicenet, "register actions, triggers and decorators through /api/v1")
```

## Context map

| Context | Style | Publishes | Consumes | Storage |
| --- | --- | --- | --- | --- |
| In-game plugin (`plugin/src/vicenet.cpp`) | customer-supplier, the supplier of game state | game state and events as JSON lines on `\\.\pipe\ViceNet` | actions and speech from the companion on the same pipe | none |
| Companion (`companion/`, one `package main`) | open host | the dashboard and the HTTP API on `127.0.0.1`, with `/api/v1` for external mods | the pipe, provider APIs, embedded lore and Living World files, game data | the install folder: `config.json`, `prompts\`, `actions\`, `triggers\`, `saves\`, `voices\`, `logs\` |
| Dashboard (`companion/web/index.html`, embedded) | conformist to the companion's API | requests to the companion's API from its own origin | the companion's API | none |
| Providers | conformist on the companion's side | completions, speech and transcripts | requests the companion builds from the provider's `BaseURL` | none |

## Component edges

| From (type) | Verb phrase | To (type) |
| --- | --- | --- |
| `ViceNet.asi` (library, loaded by VISE) | sends JSON lines over `\\.\pipe\ViceNet` to | `runGameLink` in `companion/link_windows.go` (service) |
| `tests/integration.py` (test) | plays the game's side over TCP `127.0.0.1:18095` against | `runGameLink` in `companion/link_other.go` (service) |
| Browser or HTTP client | calls | `forkWebGuard` in `companion/fork_webguard.go` (service) |
| `forkWebGuard` (service) | passes allowed requests to | `forkChoices` in `companion/fork_choices.go` (service) |
| `forkChoices` (service) | passes requests, with the select values of `POST /api/settings` and `POST /api/fw/plugins/{id}` put back to their options, to | `dashboardManual(mux)` in `companion/web.go` (service) |
| `loadConfig` in `companion/config.go` (service) | puts stored select choices back to their options through `repairChoices` in `companion/fork_choices.go`, which reads the reviewed dictionary and `i18n\<code>.json`, in | `config.json` (store) |
| `tr()` and `POST /api/i18n/translate` in `companion/i18n.go` (service) | look a key up through `i18nGet`, which reads the reviewed dictionary and its templates before | `i18n\<code>.json` in the install folder (store) |
| `companion/web/fork_i18n_ext.js` (script) | sends each memory text and bio on `#memory` and `#npc` for display to | `POST /api/i18n/translate` in `companion/i18n.go` (service) |
| `render()` in `companion/ui.go`, `listMenuRows()` in `companion/nativeui.go`, `gsRows` in `companion/gamesettings.go` (service) | translate fixed HUD text through `hudText` from | `companion/fork_i18n_ru.json`, embedded by `companion/fork_i18n.go` (store) |
| `vicenet_apps.luau`, written by `ViceNet.asi` (script) | emits each controller button's press and release as `vicenet_pad` through VISE's event bus to | the `vicenet_pad` subscriber in `ViceNet.asi` (library) |
| The `vicenet_pad` subscriber in `ViceNet.asi` (library) | puts a key event with `vk` 195 to 212 through `keyPush` into | the `g_keys` ring, which `forwardKeys` sends over the game link (queue) |
| `ViceNet.asi` (library) | writes, through `plugin/src/fork_cmap.h`, a copy of `vicenet.ttf` with the Cyrillic glyphs in its Latin-1 slots to | `scripts\vicenet_fonts\vicenet_ru.ttf` (store) |
| `rmLine` and `rfont` in the Luau of `vicenet_apps.luau` (script) | recode a Russian HUD or phone line and draw it with | `vicenet_ru.ttf`, loaded through `vise.ui.load_font` (store) |
| `sendGameSettings` in `companion/game.go` (service) | sends `PAUSELABEL` and `KITWORDS` from `sendPauseLabel` in `companion/fork_i18n.go` over the game link to | the pause row and ViceNet's settings page in `ViceNet.asi` and its Luau (library) |
| The Luau of ViceNet's settings page (script) | emits `vicenet_page` with `{ open = <bool> }` through VISE's event bus to | the pause row in `ViceNet.asi`, which calls `return_to_pause_entry` on close (library) |
| `phoneCtl` in `companion/fork_phonepad.go` (service) | sends `PHONECTL` when ViceNet's phone opens and closes, over the game link, to | `ViceNet.asi`, which turns the game phone's own controls off and on (library) |
| `uiKey` in `companion/ui.go` (service) | hands push-to-talk in a conversation to `dictateKey` in `companion/fork_dictate.go`, and phone keys to `forkPhoneKey` in `companion/fork_phonepad.go`, which turns controller codes into the keys of | `keyPhone` in `companion/ui.go` (service) |
| `suggestAsk` in `companion/fork_suggest.go` (service) | sends the conversation's context: the last 20 messages, the relation, open plans and what the contact knows, to | the `meta` role's provider (external service) |
| `dictateText` in `companion/fork_dictate.go` (service) | sends the dictation audio and the known names through `transcribeHint` to | the speech-to-text provider (external service) |
| The key event handler in `companion/game.go` (service) | records held buttons through `padTrack` for | `padIs` in `companion/fork_keys.go`, called from `keyIs` (library) |
| `companion/web/fork_pad.js` (script) | reads the browser's Gamepad API and `GET /api/fork/state` for | the dashboard's keybind buttons and language setting (UI) |
| Dashboard and API handlers (service) | read and write through `C()` and `updateConfig` | `config.json` (store) |
| Chat requests in `companion/llm.go` (service) | send `Authorization: Bearer <key>` to | `<BaseURL>/chat/completions` of a provider (external service) |
| Plugin Hub, `companion/pluginhub.go` (library) | registers | `Plugin` values from `init()` in `companion/plugin_*.go` and in fork `fork_*.go` files (library) |
| `loadGameData` in `companion/data.go` (service) | reads | `gamedata/runtime/*.tsv`, copied into the release (store) |
| `companion/lore.go`, `companion/livingworld.go` (library) | embed | `companion/lore/`, `companion/llw/` (store) |
| `build.sh` (script) | builds, tests and packages | `build/ViceNet-<version>-vise.zip` from `plugin/`, `companion/`, `gamedata/` and `package/` (store) |

## Dependency rules

| Rule | Paths | Enforced by |
| --- | --- | --- |
| Fork code lives in fork-owned files and reaches upstream code through seams, or through a hook `docs/fork.md` lists | `companion/fork_*.go`, `docs/fork.md` | review, under `CLAUDE.md` |
| The companion uses the Go standard library only | `companion/go.mod` | `companion/go.mod` lists no requirement |

## Domain rules

| Rule | Lives in |
| --- | --- |
| A request whose `Host` is not `localhost:<port>` or `127.0.0.1:<port>` gets HTTP 403 | `forkWebGuard` in `companion/fork_webguard.go` |
| A request other than `GET`, `HEAD` or `OPTIONS` with a foreign `Origin` gets HTTP 403 | `forkWebGuard` in `companion/fork_webguard.go` |
| The dashboard binds `127.0.0.1` on the configured port or the next free one up to nine above it | `runWeb` in `companion/web.go` |
| A request other than `GET` or `HEAD`, outside `/api/v1/`, counts as a manual AI call while it runs | `dashboardManual` in `companion/web.go` |
| `/api/v1` responses carry `Access-Control-Allow-Origin: http://localhost` | `companion/api.go` |
| A plugin's on/off state and settings are stored under `cfg.Plugins[<id>]` | `Config.Plugins` in `companion/config.go`, `companion/pluginhub.go` |
| A default prompt replaces the user's file on update only where the user has not edited it | `loadPrompts` in `companion/prompts.go` |
| With the language set to Russian, a dictionary entry wins over the cached translation of the same key, and a key present in the dictionary is never sent to the AI translator | `i18nGet` in `companion/fork_i18n.go` |
| A string with no whole-string entry is translated through the template that matches it, a placeholder takes the fewest characters that let the rest match, the template with the most literal characters wins, each captured part is looked up again, and results are cached | `buildTmpls` and `tmplLookup` in `companion/fork_i18n.go` |
| HUD text is translated only from the dictionary and its templates, and speech, messages and notices marked with `hudRaw` are not translated by `hudText` in the HUD frame that marks them | `hudText` and `hudRaw` in `companion/fork_i18n.go` |
| Text with no Latin letter is never sent to the AI translator | `i18nLetters` in `companion/i18n.go` |
| A font handle whose atlas fails the Cyrillic width check, run once per handle, draws a line holding a Cyrillic letter recoded in `vicenet_ru.ttf` at the same size, where the line holds no other character beyond Latin-1 after the punctuation replacements, and in VISE's default font otherwise | `cyrOk`, `rmLine` and `rfont` in the Luau of `plugin/src/vicenet.cpp` |
| A controller binding stores its firing button's code (0xC3 to 0xD4, 0xD3 the PS button and 0xD4 the touchpad) in the low byte and its held buttons as a mask in bits 12 to 29 | `isPad` and `padMask` in `companion/fork_keys.go` |
| A stored or saved select value that is no option and matches the translation of exactly one option becomes that option, and one matching none or several becomes the default at start, with a log line, and gets HTTP 400 on save | `choiceFix`, `repairChoices` and `forkChoices` in `companion/fork_choices.go` |
| A conversation gets three suggested replies from the `meta` role on open, after each new message and on Square, and none with no provider | `companion/fork_suggest.go` |
| While ViceNet's phone is open, in either version, the game phone's own controls are off | `phoneCtl` in `companion/fork_phonepad.go`, and the `PHONECTL` handler in `plugin/src/vicenet.cpp` |
| Of the controller bindings one press completes, only those with the most buttons match, and a binding ends on its firing button's release | `padIs` in `companion/fork_keys.go` |
| Saving a provider keeps its stored key when `api_key` is absent or masked | `POST /api/providers/{id}` in `api` of `companion/web.go` |
