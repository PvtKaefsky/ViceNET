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
| `forkWebGuard` (service) | passes allowed requests to | `dashboardManual(mux)` in `companion/web.go` (service) |
| `tr()` and `POST /api/i18n/translate` in `companion/i18n.go` (service) | look a key up through `i18nGet`, which reads the reviewed dictionary before | `i18n\<code>.json` in the install folder (store) |
| `render()` in `companion/ui.go`, `listMenuRows()` in `companion/nativeui.go`, `gsRows` in `companion/gamesettings.go` (service) | translate fixed HUD text through `hudText` from | `companion/fork_i18n_ru.json`, embedded by `companion/fork_i18n.go` (store) |
| `vicenet_apps.luau`, written by `ViceNet.asi` (script) | emits each controller button's press and release as `vicenet_pad` through VISE's event bus to | the `vicenet_pad` subscriber in `ViceNet.asi` (library) |
| The `vicenet_pad` subscriber in `ViceNet.asi` (library) | puts a key event with `vk` 195 to 210 through `keyPush` into | the `g_keys` ring, which `forwardKeys` sends over the game link (queue) |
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
| HUD text is translated only from the dictionary, and speech, messages and notices marked with `hudRaw` are not translated by `hudText` while the mark lasts | `hudText` and `hudRaw` in `companion/fork_i18n.go` |
| Text with no Latin letter is never sent to the AI translator | `i18nLetters` in `companion/i18n.go` |
| A HUD or phone line holding a character beyond U+00FF draws in VISE's default font while its own font fails the Cyrillic width check, which runs once per font handle | `cyrOk` in the Luau of `plugin/src/vicenet.cpp` |
| A controller binding stores its firing button's `VK_GAMEPAD_*` code (0xC3 to 0xD2) in the low byte and its held buttons as a mask in bits 12 to 27 | `isPad` and `padMask` in `companion/fork_keys.go` |
| Of the controller bindings one press completes, only those with the most buttons match, and a binding ends on its firing button's release | `padIs` in `companion/fork_keys.go` |
| Saving a provider keeps its stored key when `api_key` is absent or masked | `POST /api/providers/{id}` in `api` of `companion/web.go` |
