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
| `closeMenu` in `companion/ui.go` (service) | sends `PAUSEPAGE 0`, when the settings menu was opened from the pause row, over the game link to | the pause row in `ViceNet.asi`, which calls `return_to_pause_entry` (library) |
| `phoneCtl` in `companion/fork_phonepad.go` (service) | sends `PHONECTL` when ViceNet's phone opens and closes, over the game link, to | `ViceNet.asi`, which turns the game phone's own controls off and on (library) |
| `uiKey` in `companion/ui.go` (service) | hands push-to-talk in a conversation to `dictateKey` in `companion/fork_dictate.go`, and phone keys to `forkPhoneKey` in `companion/fork_phonepad.go`, which turns controller codes into the keys of | `keyPhone` in `companion/ui.go` (service) |
| `suggestAsk` in `companion/fork_suggest.go` (service) | sends the conversation's context: the last 20 messages, the relation, open plans, what the contact knows and, with the language `ru`, the Russian names of the places in it, to | the `meta` role's provider (external service) |
| `dictateText` in `companion/fork_dictate.go` (service) | sends the dictation audio and the known names through `playerSpeech` in `companion/fork_speech.go` to | the speech-to-text provider (external service) |
| `displayName` in `companion/fork_names.go` (service) | reads a name form under the key `\x00name:<name>` from, and has `askNameForm` write one into, | `i18n\ru.json` in the install folder (store) |
| `askNameForm` in `companion/fork_names.go` (service) | sends one person's name, asking for its Cyrillic form, to | the `meta` role's provider (external service) |
| `focusNames` in `companion/focusname.go` (service) | takes each person's name for the focus menu from | `forkFocusName` in `companion/fork_focusname.go` (library) |
| `dismissedAndAgreed` in `companion/companionleave.go` and `runAction` in `companion/actions.go` (service) | read Russian words about leaving through the patterns that `init()` widens in | `companion/fork_partywords.go` (library) |
| `i18nGet` in `companion/fork_i18n.go` (service) | puts the cached name forms in place of the names in a template's or the cache's translation through `nameFormsIn` for | `tr()` in `companion/i18n.go` (service) |
| `companion/web/fork_i18n_ext.js` (script) | shows the name form from the `dict` of `GET /api/i18n` in place of a text node that is exactly a name, from | `GET /api/i18n` in `companion/i18n.go` (service) |
| `render()` in `companion/ui.go` (service) | sends a bottom subtitle's first line as one `T` item holding the name run `\x03RRGGBBAA<speaker label>\x04` and the line, over the game link, to | `hsegs` and `htext` in the Luau HUD of `ViceNet.asi`, and `ovSplit` and `ovPlace` in `companion/fork_ovruns.go` for ViceNet.exe's overlay (library) |
| `harvestEnd` in `companion/voices.go` and `transcribeVanilla` in `companion/vanilla.go` (service) | hand the reason a game line was dropped through `vanillaUnheard` to `logVanillaPlaceholder`, which, while the game's own words are not read, writes it to | `ViceNet.log` (store) |
| `harvestEnd` (service) | asks whether a game line's audio is transcribed from | `gameClipTranscribe` in `companion/native_speech.go` (service) |
| `ViceNet.asi` (library) | reads each spoken line from the game's memory through `plugin/src/native_speech.h` and sends it as `nspeech` over the game link to | `handleNativeSpeechLine` in `companion/native_speech.go` (service) |
| `completeNativeSpeech` in `companion/native_speech_merge.go` (service) | takes a line's intent and topics from `classifyNativeSpeechMeaning`, whose rules `init()` widens with Russian words in | `companion/fork_native_speech.go` (library) |
| `activityDeclined` in `companion/companionactivities.go` (service) | reads a Russian yes through the pattern that `init()` widens in | `companion/fork_activities.go` (library) |
| `probe/luau_scripts.py` (script) | rebuilds `vicenet_ui.luau` and `vicenet_apps.luau` from the `appendS` and `appendU` calls in `plugin/src/vicenet.cpp` for | `probe/luau_load.cpp`, run by `probe/luau_load.sh` in the `luau-load` check (test) |
| The key event handler in `companion/game.go` (service) | records held buttons through `padTrack` for | `padIs` in `companion/fork_keys.go`, called from `keyIs` (library) |
| `companion/web/fork_pad.js` (script) | reads the browser's Gamepad API and `GET /api/fork/state` for | the dashboard's keybind buttons and language setting (UI) |
| `forkWebGuard` in `companion/fork_webguard.go` (service) | passes the `X-ViceNet-Mod` header of a request under `/api/v1/` through `touchMod` to | the external mods' last-seen times (state) |
| The companion's stores, such as people, memories, relations, phone, staff and jobs (service) | load and save through `storeRead`, `storeDecode`, `storeLoad` and `storeWrite` in `companion/fork_store.go` to | the files of the save chain under `saves\` (store) |
| `createQuest`, `offerQuest`, `decideQuest`, `questLoop`, `payQuest` and `endQuest` in `companion/quest_manager.go` (service) | change a job's state under `questMu` and save it through `companion/quest_store.go` to | `quests\quests.json` of the save chain (store) |
| `questLoop` (service) | checks the active steps against `currentWorld`, the game's last snapshot, through | the step types that `regObj` registers in `companion/quest_objectives.go`, `quest_phase23.go` and `quest_phase45.go` (library) |
| `runCarFollow` in `companion/companionmoves.go` (function) | sends, with the setting `car_follow_supervisor` on, each driver's car, speed limit and task as `CARFOL` over the game link to | `carfolTick` in `plugin/src/vicenet.cpp` (function) |
| `carfolTick` (function) | reports each driver's state once a second over the game link to | `onCarFol` in `companion/companionmoves.go`, which `/api/v1/carfollow` reads (function) |
| `runQuestIntel` in `companion/quest_intel.go` (service) | asks for a job, whose places `companion/quest_places.go` checks, from | the `default` role's provider (external service) |
| `runQuestPresence` in `companion/quest_presence.go` (service) | brings the people of a step to its place through | `ViceNet.asi` (library) |
| `offerQuest` (service) | sends the offer as a text through `npcTextsN` and ties the job to it with `attachQuestToLastText` in | the phone store of `companion/phone.go` (store) |
| `payQuest` (service) | moves the reward from the giver's cash through | `npcBucksPlayer` in `companion/items.go` (service) |
| `questEvent` in `companion/quest_events.go` (service) | reports a job's changes of state to | the event bus, through `emitEvent` (service) |
| `apiQuests` in `companion/quest_api.go` (service) | serves `/api/v1/quests` to | the dashboard and external mods (UI or external service) |
| `questCardLines` in `companion/quest_phone.go` (service) | takes the Russian words of a job card from | `companion/fork_questtext.go` (library) |
| `tools/fork_place_names.luau` (script, run once in the game by hand) | writes the Russian game's words for the labels of `tools/fork_place_labels.tsv` to | `vise.log`, which stays out of the repository (store) |
| `tools/fork_place_names.py` (script) | joins a copy of `vise.log` with `tools/fork_place_labels.tsv` into | `companion/fork_places_ru.json`, embedded by `companion/fork_places.go` (store) |
| `phoneNotes`, `phoneNoteSaved` and `phoneSub` for the phone, `questTextStep` and `questTextPlace` for a job (service) | take a place's Russian name for display through `placesShown` from | `companion/fork_places.go` (library) |
| `chatText`, `gmText` and `suggestAsk` (service) | end a request with the stored and Russian names of the places it names through `withPlaces` in | `companion/fork_places.go` (library) |
| `suggestAskPlace` in `companion/fork_suggest.go`, `setAskedMarker` in `companion/fork_placemarker.go` and `realPlace` in `companion/meetspots.go` (service) | find the place a text or a name means through `mentionsPlace`, `placeInText` and `placeByName` in | `companion/fork_places.go` (library) |
| `syncCompanionMenu` and `onCompanionMenu` in `companion/companionmenu.go`, and `menuGuns` in `companion/handover.go` (service) | send who has a menu, and the first words for a companion, for somebody else and for a person who is down, as `PMENU`, and the labels of a page as `PMPAGE`, both worded by `companion/fork_companionmenu.go`, over the game link to | `plugin/src/companionmenu.h` in `ViceNet.asi`, which draws the menu beside `Greet` and `Taunt` and reports the pick (library) |
| `runCustomers` in `companion/customers.go` (service) | spawns walk-in customers and moves them through | `ViceNet.asi` (library) |
| `apiQuests` in `companion/quest_api.go` (service) | serves the parts and templates of `companion/quest_templates.go` under `/api/v1/quests/blocks` to | the tab `Mission maker` of the dashboard (UI) |
| `npcRespondT` in `companion/dialogue.go` (service) | takes the early line of a streamed reply through `spokenBy` in `companion/fork_notes.go` from | `chatStream` in `companion/llm.go` (library) |
| `npcRespondT` (service) | gets the short request and the actions chosen for the line from | `compileDialogueContext` in `companion/ctxcompile.go` (library) |
| `rankActions`, `compactWorld` and `compileDialogueContext` in `companion/ctxcompile.go`, and `retrieveActions` in `companion/actionretrieval.go` (library) | read a Russian line with the English words of its subject added by | `actHeard` in `companion/fork_actionwords.go` (library) |
| `rollbackPrompt` in `companion/rollback.go` (service) | asks about an earlier save through `saveAskShow` in `companion/fork_saveask.go`, over the game link, with | the game's own choices beside the player, in `ViceNet.asi` (library) |
| `purchasePopup` in `companion/purchaseconfirm.go` (service) | asks whether to buy a business through `purchaseAsk` in `companion/fork_purchaseask.go`, over the game link, with | the game's own choices beside the player, in `ViceNet.asi` (library) |
| `playerPropertyPlace` in `companion/placefacts.go`, `propertyEventPeople` in `companion/property_events.go`, `holdingsNote` in `companion/rent.go` and the action `BuyFromPlayer` in `companion/ownership.go` (service) | read Russian words about property through | `companion/fork_propertywords.go` (library) |
| `createQuest` in `companion/quest_manager.go` (service) | checks a job through `questFits` in | `companion/fork_propertywords.go` (library) |
| `questTextShown` in `companion/fork_questtext.go` (library) | adds the Russian of a job's English texts as `inRussian`, on `GET /api/v1/quests?russian=1`, for | `companion/web/fork_i18n_ext.js` (script) |
| `companion/worldreg.go` (service) | loads and saves the World Registry of the save chain in | `world_registry.json` (store) |
| `runReembed` in `companion/fork_memory.go` (service) | asks once a minute for new vectors of memories saved with another model from | the embedding provider, or `localEmbed` (external service or library) |
| Phone texts and meetings in `companion/phone.go` and `companion/later.go` (service) | report through `emitShared` in `companion/fork_shared_events.go` to | the recent events of their two participants, read by `recentEvents` (state) |
| Name, group and guardrail checks in `dialogue.go`, `mygroup.go`, `namesknown.go` and `namesnpc.go` (service) | read a Russian line with stored names put in by | `latinNames` and `heardNames` in `companion/fork_names.go` (library) |
| Actions, URL decorators and LLM requests of external mods (service) | call back through `callbackRedirect` in `companion/fork_callback.go` to | an `http` address on this PC (external service) |
| `companion/web/fork_dashboard.js` and `companion/web/fork_panels.js` (script) | wrap page, save and refresh functions of | `companion/web/index.html` (UI) |
| `plugin/tests/fork_plugin_check.sh` (test) | builds with the stand-in natives of `plugin/tests/fork_plugin_host.h` | `plugin/src/vicenet.cpp` (library) |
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
| A conversation gets three suggested replies from the `meta` role on open, after each new message and on Square, only on Square while the last text is the player's own, and none with no provider or where the answer stopped at the token limit | `companion/fork_suggest.go` |
| With the language `ru`, the phone shows a conversation's notes in Russian, and the stored notes stay English | `phoneNotes`, `phoneNoteSaved` and `phoneNoteText` in `companion/fork_phonenote.go` |
| A place's Russian name is used for display on the phone, in the note to the AI and for matching. The display changes no saved text, action, search or `/api/v1` reply. A text that the AI or the player writes can hold a Russian name, and is saved as written | `placesShown`, `withPlaces` and `placesIn` in `companion/fork_places.go` |
| A place asked for by name is looked up by its whole stored name, then by its Russian name in any grammatical case, then by upstream's search, and the nearest of several is taken | `placeByName` in `companion/fork_places.go`, `realPlace` in `companion/meetspots.go` |
| A place's stored name without a point, such as one that only an earlier save holds, leads to the nearest place with the same Russian name | `placeByName` in `companion/fork_places.go` |
| Before the list of places is searched, words such as `your office` or `твой офис` name a place the player owns. `my` and `мой` do so only where the player is meant, as in `ArrangeMeeting` | `playerPropertyPlace` in `companion/placefacts.go`, `ownPlaceWords` in `companion/fork_propertywords.go` |
| With the language `ru`, a contact who answers `Дай метку на карте` in a one-person conversation, sets no marker and does not refuse gets one set for them: at the place the answer names, else the one their last text names, else the planned meeting, else their own location | `markerAfterAsk` and `setAskedMarker` in `companion/fork_placemarker.go` |
| While ViceNet's phone is open, in either version, the game phone's own controls are off | `phoneCtl` in `companion/fork_phonepad.go`, and the `PHONECTL` handler in `plugin/src/vicenet.cpp` |
| Of the controller bindings one press completes, only those with the most buttons match, and a binding ends on its firing button's release | `padIs` in `companion/fork_keys.go` |
| With the language `ru`, a name with no Cyrillic letter is shown as its cached name form, or as it is until `meta` has answered whole, and `You`, `someone` and `stranger` through the dictionary | `displayName` in `companion/fork_names.go` |
| The name writer asks `meta` at most once at a time per name, again no sooner than 60 seconds after a failed call, or a rejected answer where the cache holds no name form, and at most three times per name while the companion runs. A cached name form that may be cut is asked for once more, and replaced by an accepted one that is not | `askNameForm` and `nameFormCut` in `companion/fork_names.go` |
| A name form is accepted only as one line of valid UTF-8, at most 80 bytes after trimming, with a Cyrillic letter and no control character, whose answer did not stop at the token limit | `nameFormAnswer` and `askNameForm` in `companion/fork_names.go` |
| Name forms are used for display, for Whisper's name hints and for matching Russian text against stored names: stored names, LLM prompts, saves, `ViceNet.log` and API replies keep the original, except the `dict` of `GET /api/i18n` | `displayName` and its callers `speakerLabel`, `phoneRowName`, `talkLabel` and `hintPrompt`, `latinNames`, and `i18nGet` |
| A line of the player that names nobody near in a known form is read for a misheard first name of exactly one person near, except where the word is in the list of ordinary words | `heardNames`, `nameMisheard`, `nameSound` and `nameStop` in `companion/fork_names.go` |
| A stored player's name that is a lead's gives way to the character the game reports | `playerName` in `companion/npcs.go`, `leadNamed` in `companion/fork_player.go` |
| A lead's biography is stored under `player_bios`, and `player_bio` holds the shared one and the one of an older ViceNET | `playerBioOf`, `setPlayerBio` and `splitPlayerBio` in `companion/fork_player.go` |
| A speaker label is the display name with ` (whispering)`, ` (to themselves)` or ` (on the phone)` translated through the dictionary's templates `{1} (whispering)`, `{1} (to themselves)` and `{1} (on the phone)` | `speakerLabel` in `companion/fork_names.go` |
| With the language `ru`, the focus menu shows a stored Cyrillic name or the cached name form, at most 47 bytes, and asks for a missing form only for the person the player looks at | `forkFocusName` in `companion/fork_focusname.go` |
| A name run is drawn in its own colour, or in the pass colour in a dark pass, and the next run starts at its measured end | `ovSplit`, `ovPlace` and `ovPieceRGB` in `companion/fork_ovruns.go`, and `hsegs` and `htext` in the Luau of `plugin/src/vicenet.cpp` |
| A game line that is not written down is logged, unless the game's own words are read, with the first reason that applies, of 15 | `vanillaTextWhy`, `vanillaCheckWhy`, `vanillaClipWhy` and `vanillaWords` in `companion/vanilla.go`, `vanillaPend` and `flushVanillaPending`, `slotTakenWhy` and `playerFirst` in `companion/fork_speech.go`, `onVanillaSpeech` in `companion/convo.go` |
| A game line's words are read from the game while `log_vanilla_speech` is on and `game_speech_recognition_mode` is `native`, the default, or `hybrid`. Its audio is transcribed with `legacy_stt`, and with `hybrid` only where the game held no words for it | `gameSpeechRecognitionMode` and `shouldTranscribeGameSpeech` in `companion/native_speech.go` |
| A Russian game line gets the intent and the topics of its English counterpart, and a line that no rule reads is `casual_conversation` | `classifyNativeSpeechMeaning` in `companion/native_speech_memory.go`, `companion/fork_native_speech.go` |
| A button of the companion or Interact menu that opens another page ends in `...` in every language | `menuShown` in `companion/companionmenu.go`, `companionMenuWord` in `companion/fork_companionmenu.go` |
| The written Luau uses no global VISE does not provide: `utf8`, `os`, `io`, `debug`, `coroutine`, `loadfile`, `dofile` or `print` | `luau-load` in `probe/checks.sh`, through `probe/luau_load.cpp` |
| A job's step is done when the check of its type passes, and for `PersuadeNPC`, `ObtainInformation` and `MakeDecision` that check waits until the `default` role has judged a line | `objHandlers` in `companion/quest_objectives.go`, `judgeStep` in `companion/quest_phase23.go` |
| With the language `ru`, the player reads the words ViceNet puts together for a job's steps, reasons, progress and outcomes in Russian, and AI prompts and `/api/v1` replies hold them in English. The dashboard asks for that Russian with `?russian=1`, and a step or reason that ViceNET does not know goes whole to the AI translator there. What a person or the AI wrote stays as written, except that a step's own description is looked up in the reviewed dictionary, and that a whole stored place name in a step has its Russian name on the phone, in notices and on the map label. The dashboard keeps the stored name | `questTextStep`, `questTextStored`, `questTextOf` and `questTextPublic` in `companion/fork_questtext.go`, `objWords` in `companion/quest_manager.go` |
| While an offer waits in a conversation, its three answers show in place of suggested replies, and none show while the message field holds text | `suggestFor` in `companion/fork_suggest.go`, `questTextAnswers` in `companion/fork_questtext.go` |
| Suggested replies and the answers to a job offer look like the player's own messages. The picked one has a white border on ViceNet.exe's panel and on the phone panel, and the mark `●` on the game phone's screen | `drawSuggestions` in `companion/fork_suggest.go`, `drawThread` in the Luau of `plugin/src/vicenet.cpp`, `layout` in `plugin/scripts/vicenet_phone_screen.luau` |
| A store file that cannot be read from disk or is not whole JSON is kept beside the new one under a name ending in `.damaged-<time>`, the copy of the newest snapshot that has it takes its place, and bytes that could not be saved are tried again with the next save | `readSave` and `setAside` in `companion/savesafe.go`, `companion/fork_store.go` |
| Where `config.json` cannot be read, the settings come from `config.json.bak`, and the unreadable file is kept as `config.bad.json` before the next save | `readConfig` and `setConfigAside` in `companion/config.go` |
| A masked DevBridge token in a settings request leaves the stored token as it is | `dashDropMasked` in `companion/fork_dashsecret.go` |
| Only the two participants of a text or a meeting have it in their recent events, and only in the save chain it happened in | `emitShared` and `withSharedEvents` in `companion/fork_shared_events.go` |
| An external mod's callback address is `http` on `127.0.0.1` or `localhost`, and a callback is not redirected from there to another host | `callbackIsLocal` and `callbackRedirect` in `companion/fork_callback.go` |
| With local Whisper, one game line is transcribed at a time, and none starts while a clip of the player waits or is transcribed | `localGameSlot` and `playerFirst` in `companion/fork_speech.go` |
| Game lines are transcribed as English, and the player's clips in the chosen speech language | `transcribe` in `companion/stt.go`, `playerSpeech` in `companion/fork_speech.go` |
| With the language `ru`, only a Windows voice that speaks Russian is used, and in another language with no voice of its own every Windows voice is. A person speaks only with a voice of their own sex, and without one the line is shown with no sound | `sapiOfLang` in `companion/fork_voices.go`, `sapiFallback` in `companion/tts.go` |
| A voice volume of 0 mutes every AI voice, the narrator included | `lineVolume` in `companion/fork_mute.go` |
| A person ViceNET left standing still on a road for 2 seconds is sent to a safe spot, 3 times at most for one place, and never a story lead, a character the game protects, a walk-in customer, a person of the current step of a running job or a person something else holds | `clearRoad` and `leftOnRoad` in `companion/fork_offroad.go` |
| Walk-in customers come only to an employee on duty whose role is marked `Customer-facing?`, while the player is within 150 metres of the workplace, and at most `customer_max_at` are at one place at once, those who are leaving not counted | `custTick` in `companion/customers.go` |
| The companion menu, or `Revive` for a person who is down, is offered on at most 8 people within 12 metres while the player is on foot. In a fight the companion menu holds only the hand-overs | `companionMenuPeople` and `onCompanionMenu` in `companion/companionmenu.go`, `aidDownPeople` in `companion/aidmenu.go`, `fmFight` in `plugin/src/companionmenu.h` |
| The Interact menu is offered on the nearest calm people who are not companions, up to 16 people with a menu in all, and never in a fight. A greeting plays at once. A hug, a kiss or a touch is asked for in talk, and the person answers | `interactPeople`, `interactCan` and `interactDo` in `companion/interactmenu.go` |
| Situations, such as a meal or a drive together, are recognised from the game's snapshot and events with no model call. A situation is suspected below a confidence of 0.4, recognised from 0.4 and active from 0.7 | `actsTick` and `actsOnEvent` in `companion/activities.go` |
| A companion's needs change with no model call. A companion suggests an activity only where the highest need, after each need's weight, is 60 or more, the party's state is `Normal`, and the player is not fighting, wanted, in a conversation or driving faster than 12 metres a second | `needsTick` and `maybeSuggest` in `companion/companionacts.go` |
| The player's words within 10 minutes accept, decline, postpone or cancel a companion's invitation, and an unclear answer leaves it open. An accepted invitation becomes a planned activity | `offersOnPlayerLine`, `offerAccept` and `offersTick` in `companion/companionacts.go` |
| The party's state is `Combat`, `Recovering`, `Stealth`, `Cautious` or `Normal`, worked out from the game's snapshot and the player's words. In `Recovering`, `Stealth` and `Cautious`, companions whisper and are heard within 4 metres, and reactions, continuations and Game Master scenes are held back | `partyStealthState`, `stealthWhisper` and `stealthHolds` in `companion/stealthparty.go` |
| A companion leaves by the model's `StopFollowing` only where the companion's words of the last 15 seconds, or the player's words to the companion of the last 60, are about leaving | `quitInWords` in `companion/actions.go`, `companion/fork_partywords.go` |
| With the language `ru` and no action from the AI, a companion who is told face to face in Russian to leave and agrees in Russian leaves. Without an action, words that only end the day or say goodbye do not make them leave | `dismissedAndAgreed` in `companion/companionleave.go`, `companion/fork_partywords.go` |
| Which employee or companion drives which car behind the player is decided in ViceNet.exe. With `car_follow_supervisor` on, which is the default, the plugin steers at most 8 drivers, and with it off ViceNet.exe sends the drive orders itself. The car for companions with no seat is steered by the plugin only with `car_follow_supervisor_overflow` on, which is off by default | `runCarFollow` in `companion/companionmoves.go`, `carfolTick` in `plugin/src/vicenet.cpp` |
| An old copy of a person is removed with `despawn_hard`, and once more after 4 seconds where the copy is still there | `despawnPed` in `companion/outfits.go` |
| A pick in the companion menu is turned back into its English label before it is compared, and the names of guns are not translated | `companionMenuPick` and `companionMenuLabels` in `companion/fork_companionmenu.go` |
| A job written in a given shape has 1 to 5 parts, and the answer the model writes has exactly those parts in their order. An `AcquireItem` step for a thing in the car is then joined to the `AcquireVehicle` step before it | `checkBlocks` and `intelShape.check` in `companion/quest_templates.go`, `foldCarItems` in `companion/quest_intel.go` |
| A landlord job keeps its decision's options in English, as its template spells them. With the language `ru`, a job with other options is refused, and the player reads them in Russian | `questFits` and `landlordOptionsShown` in `companion/fork_propertywords.go` |
| A random mission template is not one of the last 8 drawn at random | `randomTemplate` in `companion/quest_templates.go` |
| With the setting `ctx_optimize` on, which is the default, a person's line is asked for with a short request within a token budget, and only the actions that fit the line are offered. With it off, or with one of the dialogue prompts edited by the user, the whole prompts are sent | `compileDialogueContext` and `legacyDialogueCustomized` in `companion/ctxcompile.go`, `retrieveActions` in `companion/actionretrieval.go` |
| The English words that `actHeard` adds to a Russian line serve the choice of actions and of the parts of the short request, and reach neither the AI nor the player | `actHeard` in `companion/fork_actionwords.go` |
| A spoken line has an importance from 0 for a greeting to 9 for a request to remember, found by its words with no model call | `lineImportance` in `companion/memfilter.go`, `companion/fork_memwords.go` |
| An outing is a job of the category `hangout` with at most five steps. It pays no money | `companion/hangout.go` |
| A field in the World Registry takes its value from the player's own change, else from a mod, else from ViceNet | `companion/worldreg.go` |
| When the game's clock falls more than 30 game minutes behind the furthest point seen, ViceNet asks once whether to wipe what it recorded after that point. Without an answer in the game nothing is wiped, and the dashboard goes on asking | `timelineTick` in `companion/rollback.go`, `saveAskShow` in `companion/fork_saveask.go` |
| A business is bought only after the player picks `Purchase`. The pick counts only while the offer is open on the price and terms shown, and without a pick the offer stays open | `purchaseAsk` in `companion/fork_purchaseask.go`, `purchasePopup` in `companion/purchaseconfirm.go` |
| A line of a streamed reply is spoken before the reply has ended only where it holds none of the model's notes, and then no other line of that reply is spoken | `spokenBy` in `companion/fork_notes.go` |
| An answer in pieces that ends without an error and holds no text is asked for once more, whole and with the same token limit | `chatWithS` in `companion/llm.go` |
| The pause row asks for its own place in the pause menu, and is registered without it where VISE answers with anything but `VISE_OK` | `pauseEntryRegister` in `plugin/src/vicenet.cpp` |
| A clothing change that would undress a person under 18, or put underwear, swimwear or the sexy style on them, is refused, a person whose age is not known counts as under 18, and the player is exempt | `youthRefused`, `youthClothesOK` and `youthStyle` in `companion/fork_youth_clothes.go` |
| AI call logs dated more than 14 days ago are deleted | `pruneCallLogs` in `companion/fork_calllogs.go`, called from `companion/llm.go` |
| The reason ViceNet's own window is hidden, `no game window`, `not in front` or `paused`, is logged when it changes | `ovHideReason` and `ovNoteHide` in `companion/fork_overlay.go` |
| The phone counts as drawable while the game phone is up, drawing has not failed, and either the HUD callback ran in the last 3 seconds or the phone's screen library is loaded, the view, if there is one, is the tile's, and no page opened without the tile has come since the phone came up or the tile was last tapped | `phoneOk` in the Luau of `plugin/src/vicenet.cpp` |
| Saving a provider keeps its stored key when `api_key` is absent or masked | `POST /api/providers/{id}` in `api` of `companion/web.go` |
