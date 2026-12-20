# Glossary

| Term | Context | Definition | Code name | Avoid |
| --- | --- | --- | --- | --- |
| Upstream | fork | The repository `trevaun23/ViceNET`, branch `main`, reached through the git remote `upstream`. | `upstream/main` | origin, parent |
| Upstream-owned file | fork | A path that exists on `upstream/main`, changed by the fork only where no seam can do the job. | `docs/fork.md` table | core file |
| Fork-owned file | fork | A path that does not exist on `upstream/main`, such as `companion/fork_<name>.go`. | `fork_` prefix | custom file |
| Sync | fork | A merge of `upstream/main` into the fork's `main` through GitHub's **Sync fork** button, or through a pull request where GitHub reports a conflict. | none | rebase, update |
| VISE | game | The plugin loader of the VIctory-based GTA VI build that loads `ViceNet.asi`. | none | |
| In-game plugin | game | The freestanding C++ DLL `ViceNet.asi` that reads the world through game natives and runs actions in the game. | `plugin/src/vicenet.cpp` | mod, ASI |
| Companion | companion | The Go program `ViceNet.exe` that holds NPC dialogue, memory, voices, actions, triggers and the dashboard. | `companion/`, `package main` | server, backend |
| Game link | companion | The JSON-lines connection between the in-game plugin and the companion, on `\\.\pipe\ViceNet` under Windows and TCP `127.0.0.1:18095` elsewhere. | `runGameLink` | socket |
| Dashboard | companion | The web page and HTTP API the companion serves on `127.0.0.1` at the configured port or the next free one up to nine above it. | `runWeb`, `companion/web/index.html` | web UI, admin panel |
| Dashboard guard | companion | The fork's handler wrapper that refuses a foreign `Host`, and a foreign `Origin` on methods other than `GET`, `HEAD` and `OPTIONS`, with HTTP 403. | `forkWebGuard` | CORS filter, firewall |
| Install folder | companion | The folder of `ViceNet.exe`, or the one `-dir` names, holding `config.json`, `prompts`, `actions`, `triggers`, `saves`, `voices` and `logs`. | `-dir` flag | data dir |
| Provider | companion | An LLM, TTS or STT service the user configures by base URL and key. | `Provider` | backend, vendor |
| Role | companion | A named LLM use, such as `default` or `memory`, mapped to a provider and models. | `Role`, `cfg.Roles` | profile |
| Plugin | companion | A companion extension registered with the Plugin Hub, with its own settings, actions and tick. | `Plugin`, `registerPlugin` | in-game plugin, add-on |
| Plugin Hub | companion | The registry that takes a `*Plugin` from `init()` and stores its state under `cfg.Plugins[<id>]`. | `companion/pluginhub.go` | plugin manager |
| Seam | companion | A registration function that lets a new file extend the companion without editing an upstream file. | `registerPlugin`, `registerExternalDecorator`, `registerEventSchema`, `metaDefine` | hook, extension point |
| Decorator | companion | A named value a prompt template reads, defined in code or registered through the API. | `Decorator` | variable, macro |
| Action | companion | Something an NPC can do in the game, defined in code or as YAML in the install folder. | `ActionDef` | command |
| Trigger | companion | A rule that reacts to game events, defined in code or as YAML in the install folder. | `Trigger` | hook, listener |
| External mod | companion | A separate process that registers decorators, actions, triggers and events through `/api/v1`, sending no `Origin` header. | `/api/v1` | client |
| Living World | companion | RageMC's Leonida extension pack, embedded from `companion/llw/`. | `companion/livingworld.go` | |
| Reviewed dictionary | companion | The fork's embedded Russian translations of the in-game and dashboard text, keyed as `tr()` keys its strings, which win over the AI translator's cache. | `companion/fork_i18n_ru.json`, `i18nGet` | Russian cache, ru.json |
| Translation key | companion | A trimmed UI string with every number replaced by `#`, the key of the dictionary and the `i18n\<code>.json` cache. | `i18nNum` | |
| Translation template | companion | A reviewed dictionary entry whose key and value hold the placeholders `{1}`, `{2}` and so on, which translates text built at runtime around names, places and numbers. | `buildTmpls`, `tmplLookup` | pattern, format string |
| Speech mark | companion | A mark `hudRaw` puts on a speech line, message or notice so that `hudText` leaves it untranslated in the HUD frame that marks it. | `hudRaw`, `hudRawFrame` | |
| Remap font | game | `vicenet_ru.ttf`, the copy of `vicenet.ttf` the plugin writes with the Cyrillic glyphs in U+00C0 to U+00FF in CP1251 order, `Ё` in U+00A8 and `ё` in U+00B8. | `plugin/src/fork_cmap.h`, `rfont` | Russian font |
| Recoded line | game | A HUD or phone line whose Cyrillic letters are replaced by their slots in the remap font before it is drawn with it. | `rmLine` | |
| HUD font fallback | game | Drawing a HUD or phone line in VISE's default font where its font's atlas lacks Cyrillic and the line holds a character beyond Latin-1 that the remap font does not draw. | `cyrOk` | font patch |
| Choice repair | companion | Putting a select setting stored or saved as the translation of exactly one option back to that option, at start and on save. | `repairChoices`, `forkChoices` | migration |
| Suggested reply | companion | One of three replies the `meta` role writes for the player in a phone conversation, picked with the D-pad and sent with Cross. | `companion/fork_suggest.go` | quick reply, autocomplete |
| Dictation | companion | Push-to-talk in a phone conversation, which puts the recognized text into the message field and talks to no NPC. | `dictateKey` | voice input |
| `PAUSELABEL` | game | The game-link message that carries the pause row's label, `ViceNet Settings` as `hudText` gives it. | `sendPauseLabel` | |
| `KITWORDS` | game | The game-link message that carries the translations of VISE ui_kit's `Select`, `Exit`, `Back`, `On` and `Off` for ViceNet's settings page. | `sendPauseLabel` | |
| `vicenet_page` | game | The VISE event that ViceNet's settings page emits with `{ open = <bool> }` when it opens or closes. | `vicenet_page` | |
| `PHONECTL` | game | The game-link message that turns the game phone's own controls off with `1` while ViceNet's phone is open and on with `0`. | `phoneCtl` | |
| Controller binding | companion | A ViceNet key field set to a controller button or a button combination instead of a keyboard key. | `isPad` | gamepad key, pad key |
| Button combination | companion | A controller binding of held buttons and one firing button, stored as the firing button's code in the low byte and the held buttons as a mask in bits 12 to 29. | `padMask` | chord, combo |
| Firing button | companion | The button of a combination whose press fires the binding and whose release ends it. | low byte of the binding | trigger button |
| `vicenet_pad` | game | The VISE event that ViceNet's apps script emits on each controller button's press and release, with the button's code and state. | `vicenet_pad` | pad message |
