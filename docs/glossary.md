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
| Suggested reply | companion | One of the three replies the phone offers the player in a conversation, written by the `meta` role or, with the language `ru` in a one-person conversation where the contact's last text names a place, two of them fixed questions, picked with the D-pad and sent with Cross. | `companion/fork_suggest.go` | quick reply, autocomplete |
| Dictation | companion | Push-to-talk in a phone conversation, which puts the recognized text into the message field and talks to no NPC. | `dictateKey` | voice input |
| `PAUSELABEL` | game | The game-link message that carries the pause row's label, `ViceNet Settings` as `hudText` gives it. | `sendPauseLabel` | |
| `KITWORDS` | game | The game-link message that carries the translations of VISE ui_kit's `Select`, `Exit`, `Back`, `On` and `Off` for ViceNet's settings page. | `sendPauseLabel` | |
| `PHONECTL` | game | The game-link message that turns the game phone's own controls off with `1` while ViceNet's phone is open and on with `0`. | `phoneCtl` | |
| Controller binding | companion | A ViceNet key field set to a controller button or a button combination instead of a keyboard key. | `isPad` | gamepad key, pad key |
| Button combination | companion | A controller binding of held buttons and one firing button, stored as the firing button's code in the low byte and the held buttons as a mask in bits 12 to 29. | `padMask` | chord, combo |
| Firing button | companion | The button of a combination whose press fires the binding and whose release ends it. | low byte of the binding | trigger button |
| `vicenet_pad` | game | The VISE event that ViceNet's apps script emits on each controller button's press and release, with the button's code and state. | `vicenet_pad` | pad message |
| Written script | game | One of the two Luau scripts the in-game plugin writes at every game start, `scripts\vicenet_ui.luau` and `scripts\vicenet_apps.luau`, as text with its run-time values filled in. | `appendS`, `appendU`, `probe/luau_scripts.py` | generated Luau |
| Forbidden global | game | A Luau global VISE does not provide to a script, one of `utf8`, `os`, `io`, `debug`, `coroutine`, `loadfile`, `dofile` and `print`, whose use anywhere in a written script fails `luau-load`. | `GlobalUses` in `probe/luau_load.cpp` | banned API |
| Speaker label | companion | A subtitle speaker's display name followed by its label, such as ` (whispering)`, ` (to themselves)` or ` (on the phone)`, where one applies. | `speakerLabel` | name tag |
| Name run | game | An inline run at the start of a `T` item, the byte `0x03`, eight hex digits `RRGGBBAA` of its colour, a speaker label with `:`, then the byte `0x04`, which the drawer measures and draws in that colour. | `ovSplit`, `hsegs` | name prefix |
| Display name | companion | The form of a person's name that ViceNet shows: with the language `ru`, the cached name form where one exists, the dictionary's translation for `You`, `someone` and `stranger`, and otherwise the name as it is stored. | `displayName` | translated name |
| Name writer | companion | The companion code that sends a person's name to the `meta` role and asks for its Cyrillic form, at most three times per name. | `askNameForm`, `namePrompt` | name translator |
| Name form | companion | The Cyrillic form of a name that the name writer received and accepted, kept in `i18n\ru.json` under the key `\x00name:<name>`, shown for the name and matched in Russian text. | `nameFormKey`, `nameFormAnswer` | transliteration |
| Stored name | companion | The name of a place in ViceNet's game data, used in saves, actions, searches and `/api/v1` replies. | `Place.Name` | English name, original name |
| Old place name | companion | A name that a place had in an earlier version of the game data and that only texts and jobs of earlier saves hold. | `tools/fork_place_old_names.tsv` | |
| Russian name | companion | The words of the Russian game that ViceNet keeps for a place's stored name, shown on the phone with the language `ru`. | `placeRu`, `companion/fork_places_ru.json` | translated name, name form |
| Placeholder text | companion | A description of a game line's kind that `speechContexts` holds after `viConvLabels` is merged into it, shown in parentheses over the speaker until the line's words are read from the game or written down from its audio. | `speechContexts`, `onVanillaSpeech` | game-line label |
| Save chain | companion | A named set of save files, one of which is current, that keeps its own people, memories, relations, phone, staff and jobs. | `cfg.SaveChain`, `chainDir` | save slot, profile |
| Store | companion | One kind of saved data of a save chain, held in memory and written to its own JSON file. | `storeLoad`, `storeWrite` | database |
| Set-aside file | companion | A store file that could not be read, kept beside the new one under a name ending in `.damaged-<time>`. | `storeAside`, `setAside` | backup |
| Save snapshot | companion | One file that holds every JSON file of a save chain as it was at one moment, up to five of them for a chain, of which the one the player picks on the dashboard is restored at the next start, `Снимки сохранения` in Russian for the page that lists them. | `takeSnapshot`, `applyPendingRestore` | backup |
| Companion order | companion | One thing the player tells a companion to go and do, such as taking the wheel or coming back, checked, started and cancelled in one place, `приказ` in Russian. | `CompanionOrder`, `startCompanionOrder` | command |
| Companion activity | companion | One of the four choices under `Activities...` in a companion's orders, Mingle, Sandbox, Make a Plan and Invite Friend, which the player asks for in words and the companion answers, `Занятия...` in Russian. | `CompanionActivityRequest`, `requestCompanionActivity` | situation |
| System Prefix | companion | A standing instruction the user writes on the dashboard, added to the system message of every AI request it applies to, `Системные префиксы` in Russian for the list. | `SystemPrefix`, `companion/prompt_prefixes.go` | prompt template |
| Automatic speech detection | companion | Taking the player's speech from the microphone with no key held, `Автоматическое определение речи` in Russian. | `autoMic`, `runAutoSpeech` | dictation |
| Re-embedding | companion | Computing the vector of a memory again because it was saved with another embedding model than the configured one. | `reembedStale` | migration |
| Shared event | companion | A recent event, such as a text or an agreed meeting, that only its two participants have. | `emitShared` | private event |
| Job outfit | companion | A whole outfit a job gave a person, recorded so that it is never taken for their own. | `noteJobOutfit`, `jobOutfit` | uniform |
| Game line | companion | A line a person speaks with the game's own voice, whose words ViceNet can read from the game or write down from its audio. | `onVanillaSpeech`, `handleNativeSpeechLine` | vanilla line |
| Native speech recognition | game | Reading a game line's words, speaker and listener from the game's memory while the line plays, on while `log_vanilla_speech` is on and `game_speech_recognition_mode` is `native`, its default, or `hybrid`. | `plugin/src/native_speech.h`, `companion/native_speech.go` | transcription |
| Line meaning | companion | What ViceNet reads from a line's words with no model call: its intent, tone, topics and an importance from 0 to 1, which is not the importance of a line. | `classifyNativeSpeechMeaning` | |
| Junk phrase | companion | A phrase that Whisper writes for noise or silence, such as `Продолжение следует`, and that is dropped where the text holds nothing else. | `ruJunk` | hallucination |
| Beat | companion | A gesture or an action written between asterisks in an NPC's reply, which is not read aloud. | `ruBeat` | stage direction |
| Windows voice | companion | A speech voice installed in Windows that ViceNet speaks with through SAPI. | `windowsSay`, `sapiOfLang` | system voice |
| Phone tile | game | The screen area of the game's own phone in which VISE lets a mod draw an app. | `view.tile`, `phoneOk` | phone app window |
| Step limit | game | The 120000 steps at which VISE stops one callback of a script, where a step is one Luau VM interrupt outside garbage collection, such as at a call, a return or a turn of a loop, and is a different thing from a job's `Step`. | `count_steps` in `probe/luau_load.cpp` | |
| Job | companion | Work that a person ViceNet knows gives the player by text, made of steps and an optional reward, `задание` in Russian, which is a different thing from an employee's job. | `Quest` | mission |
| Offer | companion | A text in which a giver proposes a job to the player, `предложение` in Russian. | `offerQuest` | request |
| Waiting offer | companion | An offer the player has not answered and whose time has not run out, `ждёт вашего ответа` on the Russian dashboard. | `QPending`, `liveOfferIn` | open job |
| Answer | companion | The player's choice on a waiting offer, one of `Accept`, `Deny` and `Deny (Silent)`, in Russian `Принять`, `Отклонить` and `Отклонить (молча)`. | `decideQuest`, `questTextAnswers` | reply, button |
| Step | companion | One thing a job asks the player to do, checked by its type's handler, `цель` in Russian notices. | `QuestObjective`, `regObj` | task |
| Giver | companion | The person who offers a job and pays its reward, `тот, кто дал задание` in Russian. | `GiverKey`, `GiverName` | client, quest giver |
| Job card | companion | The lines under an offer's text on the phone: the job's title, steps, reward, place, and expiry or state. | `questCardLines` | quest panel |
| Safe spot | companion | A place on the game's own walking map near a person, such as a pavement, which the game names on request, and which counts for a person left on a road when it is outdoors and at most 40 metres away. | `PEDSAFE`, `pedSafeSpot` | safe place, pavement |
| Current step | companion | The step of a running job that the player has to do now, whose people are not sent off a road. | `inQuestStep`, `liveSteps` | next step |
| Mission maker | companion | The dashboard tab where the player picks a mission template, or one to five mission parts, for a job, `Конструктор заданий` in Russian, where mission is the name upstream shows for a job. | `companion/quest_templates.go` | quest editor |
| Mission part | companion | A type of step that the mission maker offers, with the label it shows. | `questBlock` | block |
| Mission template | companion | A ready order of one to five mission parts with a story idea, from which the `default` role writes a job. | `questTemplate`, `questTemplates` | preset |
| Walk-in customer | companion | A person ViceNET spawns to come up to an employee at work, ask for what the place offers and leave, `клиент` in Russian. | `customer`, `customerOf` | visitor |
| Customer-facing role | companion | A role of employees marked so that walk-in customers come to everyone in it, `Работа с клиентами?` in Russian, which is a different thing from the LLM use called a role. | `CustomerFacing`, `roleCustomerFacing` | |
| Companion menu | game | The option beside the game's `Greet` and `Taunt` on a person who is with the player, with choices for handing over items, bags and guns, holding hands and animations, `Компаньон` in Russian, which is a different thing from the program `ViceNet.exe`. | `onCompanionMenu`, `PMENU`, `PMPAGE` | partner menu |
| Interact menu | game | The option beside the game's `Greet` and `Taunt` on a calm person who is not with the player, with choices for giving an item and for greetings, hugs and kisses, `Взаимодействие` in Russian. | `interactPeople`, `interactDo` | companion menu |
| Focus menu | game | The list the game shows at a person in the middle of the screen, where ViceNet writes the person's name under `Greet` and `Taunt`. | `focusNames`, `plugin/src/focusname.h` | |
| Streamed reply | companion | A reply that the provider sends in pieces while the model writes it. | `chatStream` | |
| Early line | companion | The spoken line of a streamed reply, taken from the pieces that have arrived and spoken before the reply has ended. | `lineReady`, `spokenBy` | |
| Invitation | companion | A companion's or another person's proposal to do something together, such as a meal, a drink or a ride, which the player accepts, declines or postpones in words. | `Offer`, `newOffer` | job offer |
| Situation | companion | What the player and the people nearby are doing now, such as a meal or a robbery, recognised from the game with a confidence and told to the people it concerns. | `ActivitySession`, `situationNote` | |
| Companion needs | companion | The seven values of a companion from 0 to 100, hunger, thirst, fatigue, boredom, stress, social and fun, that lead to suggested activities. | `needs`, `needsTick` | |
| Whispering party | companion | The player and the companions while the party's state is `Stealth`, `Cautious` or `Recovering`, when companions whisper. | `partyStealthState`, `stealthWhisper` | |
| Driving supervisor | game | The part of the plugin that keeps the cars of employees and companions driving behind the player. | `CARFOL`, `carfolTick` | |
| Short request | companion | The request for a person's line that ViceNet cuts to a token budget by the kind of line, leaving out the least useful parts first. | `compileDialogueContext`, `ctx_optimize` | compact prompt |
| Choice of actions | companion | The ranking of the actions a person can do by how well they fit the line and the moment, whose best ones the short request offers the AI. | `rankActions`, `retrieveActions`, `actHeard` | action filter |
| Importance of a line | companion | A number from 0 to 9 that a spoken line gets from its words, which counts towards whether it becomes a memory. | `lineImportance` | priority |
| Outing | companion | A job of the category `hangout`, in which the player spends time with one or more people and no money is paid, `встреча` in Russian. | `HangoutInfo` | party, meeting |
| World Registry | companion | The records of a save chain on who owns, runs and belongs to what: properties, organizations, offices, gang territory and official vehicles, `Реестр мира` in Russian. | `companion/worldreg.go`, `world_registry.json` | Living World |
| Own place | companion | A property or business of the World Registry that belongs to the player and can be named by words such as `your office` or `твой офис`. | `playerPropertyPlace`, `ownPlaceWords` | |
| Landlord job | companion | A job about property, such as overdue rent or an offer to buy a building, whose template fixes the options of the player's decision. | `landlordOptions` | rent quest |
| Question about an earlier save | companion | The question whether to wipe what ViceNet recorded after the point an earlier save goes back to, asked in the game and on the dashboard. | `rollbackAsk`, `saveAskShow` | rollback prompt |
| Purchase question | companion | The question whether to buy a business at the agreed price, asked in the game when a price is named and when the player agrees to it. | `purchasePopup`, `purchaseAsk` | purchase popup |
