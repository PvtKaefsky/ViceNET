Status: active

# Requirements

## Dashboard guard

The dashboard guard checks every request the companion's dashboard server receives. `<port>` is the port the dashboard listens on. The guard compares `Host` and `Origin` values exactly and case-sensitively. An `Origin` of `null` is not an allowed value.

## Scenarios

| ID | Example | Given | When (actor and command) | Then (outcome, or "none") |
| --- | --- | --- | --- | --- |
| GUARD-1 | The one when a rebound domain reads the API | the dashboard listens on `<port>` | a client sends `GET /api/providers` with `Host: attacker.example:<port>` | HTTP 403, and the handler does not run |
| GUARD-2 | The one when a web page rewrites a provider's base URL | `openrouter` has the base URL `https://openrouter.ai/api/v1` | a page sends `POST /api/providers/openrouter` with `Host: 127.0.0.1:<port>`, `Origin: https://attacker.example`, `Content-Type: text/plain` and the body `{"base_url":"https://attacker.example/v1"}` | HTTP 403, and `openrouter` keeps `https://openrouter.ai/api/v1` |
| GUARD-3 | The one when an external mod writes without an `Origin` | `openrouter` has the base URL `https://openrouter.ai/api/v1` | a script sends the GUARD-2 request with no `Origin` | none: the request is served as before the guard |
| GUARD-4 | The one when a sandboxed page writes with a `null` origin | `openrouter` has the base URL `https://openrouter.ai/api/v1` | a page sends the GUARD-2 request with `Origin: null` | HTTP 403, and `openrouter` keeps `https://openrouter.ai/api/v1` |
| GUARD-5 | The one when a foreign page reads | the dashboard listens on `<port>` | a page sends `GET /api/providers` with `Host: 127.0.0.1:<port>` and `Origin: https://attacker.example` | none: the request is served as before the guard |

## Requirements

- A request whose `Host` is not `localhost:<port>` or `127.0.0.1:<port>` gets HTTP 403 and changes nothing, whatever its method. Check: the tests named for `GUARD-1`.
- A request whose method is not `GET`, `HEAD` or `OPTIONS` and whose `Origin` is present and is not `http://localhost:<port>`, `http://127.0.0.1:<port>` or `http://localhost` gets HTTP 403 and changes nothing. Check: the tests named for `GUARD-2`, `GUARD-4` and `GUARD-5`, and the probe's guard check.
- A request without an `Origin` whose `Host` is allowed is served as before the guard. Check: the tests named for `GUARD-3`, and the probe's guard check.

## Russian text in the companion

These requirements hold in every language. A first letter is the first Unicode code point of a string. Valid UTF-8 is what Go's `utf8.ValidString` accepts.

## Scenarios

| ID | Example | Given | When (actor and command) | Then (outcome, or "none") |
| --- | --- | --- | --- | --- |
| TEXT-1 | The one when an NPC line starts with a Cyrillic letter | the NPC `Maria` | the companion calls `tameFillers` on `привет, как дела?` | `Привет, как дела?`, valid UTF-8 |
| TEXT-2 | The one when a thought starts with a Cyrillic letter | none | the companion calls `plainThought` on `он опять опоздал` | `Он опять опоздал`, valid UTF-8 |
| TEXT-3 | The one when the other capitalizing sites get Cyrillic | each of `varyOpener`, `gameNameFor`, `jobLabel` and both sites in `fsAccount` | the companion passes it text whose first letter is a lower-case Cyrillic letter | the result starts with that letter upper-cased, and is valid UTF-8 |
| TEXT-4 | The one when English text is capitalized | each of the eight capitalizing sites: those of TEXT-1 to TEXT-3, and `playerBioFor` | the companion passes it ASCII text whose first letter is lower case, such as `hey, what's up?` | the same result as at `0d1ae59` |
| TEXT-5 | The one when a Cyrillic label is cut | a meetup icon label in `mapicons.go` and a name in `names.go`, each in Cyrillic and longer than its byte limit | the companion shortens it | at most the existing byte limit, valid UTF-8, and a prefix of the input apart from the `...` the icon label adds |
| TEXT-6 | The one when a translated notice is at its longest | the language `ru`, and a choice notice whose title and body each translate to Russian longer than 250 bytes, with the answers `Yes`, `No`, `Later` and `Never` | the companion packs the notice for the plugin | the title and the body are each at most 250 bytes and valid UTF-8, and the kind, title, body, secs, answers, pic and req all fit in the plugin's 700-byte `UiEntry` |
| TEXT-7 | The one when text is already in Russian | none | the companion calls `translatable` on `Мария прислала сообщение` and on `Mike sent a message` | `false` for the first, `true` for the second |
| TEXT-8 | The one when the talk prompt names an NPC | the NPCs `Михаил`, `Mateo` and `José`, and an NPC whose Cyrillic name makes the label longer than 60 bytes | the companion calls `promptLabel` for each | `TALK - МИХАИЛ`, `TALK - MATEO` and `TALK - JOSE`, and for the last NPC the longest prefix of `TALK - ` followed by the upper-cased name that is valid UTF-8 and at most 60 bytes |
| TEXT-9 | The one when a Russian notice names a place | the language `ru`, and texts no dictionary or template has | the companion shows `МЕТКА: Ocean Beach`, `СКАНЕР VCPD: погоня, район Little Haiti, звёзд розыска: 3` and `Мария sent a message` | the first two are shown as they are and never reach the AI translator, and the third is sent to it as before |

## Requirements

- Each of the eight capitalizing sites (`tameFillers`, `plainThought`, `varyOpener`, `gameNameFor`, `jobLabel`, `playerBioFor`, and the two in `fsAccount`) upper-cases the first letter of its text and returns valid UTF-8. `playerBioFor` capitalizes only four fixed English field names, so no Cyrillic text reaches it. Check: the tests named for `TEXT-1`, `TEXT-2`, `TEXT-3` and `TEXT-4`.
- ASCII input to those eight sites gives the same result as before this change. Check: the tests named for `TEXT-4`.
- The cuts in `mapicons.go` and `names.go` keep their byte limits and never split a UTF-8 sequence. Check: the tests named for `TEXT-5`.
- A notice's title and body are each capped to 250 bytes after translation, as the English ones are before it, so translation adds no bytes beyond the English caps to the plugin's 700-byte entry. Check: the tests named for `TEXT-6`.
- `translatable` returns `false` for text that holds no Latin letter, and keeps its other conditions, so neither `tr()` nor `POST /api/i18n/translate` sends such text to the AI translator. Check: the tests named for `TEXT-7`.
- With the language `ru`, `tr()` does not send a text to the AI translator that starts with a Russian label in capitals and a colon or holds a lower-case Russian word, and that holds no lower-case English word besides those inside the place names of `package/locations.txt`, such as `of`. The dictionary and the templates still apply to it. Check: the tests named for `TEXT-9`.
- `promptLabel` builds the native talk prompt as `TALK - ` followed by the NPC's name upper-cased, with its Cyrillic letters kept and every other character handled by `asciiOnly` as before, cut to at most 60 bytes without splitting a UTF-8 sequence. A name with no Cyrillic letter gives the same label as at `0d1ae59`. Check: the tests named for `TEXT-8`, and in game with the language `ru`, whether the prompt on an NPC with a Cyrillic name shows the name.

## Words in any script

These requirements cover `tokens()` in `companion/memory.go`, `grWords()` in `companion/guardrails.go`, and the offline embedder `local-hash-384`. A word is a run of Unicode letters, digits and apostrophes. A zero vector is a stored vector whose every dimension is 0.

## Scenarios

| ID | Example | Given | When (actor and command) | Then (outcome, or "none") |
| --- | --- | --- | --- | --- |
| MEM-1 | The one when a Russian line is tokenized | none | the companion calls `tokens` on `Мария рассказала о кафе на пляже` | a non-empty list holding `мария` |
| MEM-2 | The one when English text is tokenized | the ASCII corpus of the test | the companion calls `tokens` on each line | the same tokens as at `0d1ae59` |
| MEM-3 | The one when a Russian line is embedded | none | the companion calls `localEmbed` on `Мария рассказала о кафе на пляже` | a vector with at least one non-zero dimension |
| MEM-4 | The one when a Russian memory saved before the fix is recalled | no embedding provider, and a memory `Мария рассказала о кафе на пляже` stored with a zero vector | the companion recalls memories for the query `кафе на пляже` | the memory is among the results |
| MEM-5 | The one when an NPC repeats itself in Russian | none | the companion calls `grSimilar` on `слушай, я тебе уже говорил, не лезь туда` and `слушай, я же тебе говорил, не лезь туда` | at least 0.62, the threshold the repeat guard applies to the NPC's own recent lines |
| MEM-6 | The one when a memory is written from Russian lines | the language `ru`, the default `memory_segment` prompt, and an older memory that says `Kyle spoke Russian.` | the companion renders the prompt for a new memory | after the older memory, the prompt tells the model `Never write which language someone spoke`. With any other language except `en` it does the same, and with `en` it has no such rule |

## Requirements

- `tokens()` and `grWords()` find words in any script. Check: the tests named for `MEM-1` and `MEM-5`.
- `tokens()` and `grWords()` give the same tokens as at `0d1ae59` for ASCII text. Check: the tests named for `MEM-2`, and `TestGroupMentionsAndMembers` in `companion/v122_test.go`, which scores English lines with `grSimilar`.
- `localEmbed` of text that holds a word returns a vector that is not all zero. Check: the tests named for `MEM-3`.
- At load, the companion re-embeds each offline memory whose stored vector has 384 dimensions and differs from `localEmbed` of its text, where the new vector is not all zero. An offline memory is one saved by `local-hash-384`, or one saved with no model name while no remote embedding provider is configured. With no embedding provider, a memory stored with a zero vector before this change is then recalled by a query that shares its words. Check: the tests named for `MEM-4`. Memories saved with another model than the configured one are covered by `STORE-1`, `STORE-2` and `STORE-3`.
- With any language except `en`, the default `memory_segment` prompt ends with the rule never to write which language someone spoke. The `game_language` decorator returns the code of the chosen language. Check: the tests named for `MEM-6`.

## Reviewed Russian dictionary

The dictionary is the fork-owned file `companion/fork_i18n_ru.json`, loaded by `companion/fork_i18n.go`. Its keys are the keys `tr()` and the dashboard produce: the trimmed English string with every number replaced by `#`. The cache is `i18n\ru.json` in the companion's data folder. A fixed string is UI text written in the code, with no name or free text inserted at runtime. A Russian value with `#` is worded so that any number fits in its place, as `Сообщений: #` is, since one value serves every count.

## Scenarios

| ID | Example | Given | When (actor and command) | Then (outcome, or "none") |
| --- | --- | --- | --- | --- |
| I18N-1 | The one when Russian is chosen without an AI provider | a fresh data folder and no AI provider | a client sends `POST /api/language` with `{"code":"ru"}`, then `GET /api/i18n` | the reply holds the dictionary's Russian value for a fixed HUD string from `companion/ui.go` |
| I18N-2 | The one when the cache disagrees with the dictionary | the cache holds an AI translation for a key the dictionary has, and an entry for a key it lacks | the companion translates both keys into `ru` | the first gets the dictionary's value, the second the cache's |
| I18N-3 | The one when the dictionary file is read | none | the test reads `companion/fork_i18n_ru.json` | valid JSON, no empty value, each value holds as many `#` as its key, and each value whose key holds `ViceNet` holds `ViceNet` |
| I18N-4 | The one when an in-game string has no entry | none | the test collects every fixed string of the HUD from `companion/ui.go`, of the settings page from `companion/gamesettings.go`, and of `companion/form.go`, `companion/ask.go`, `companion/employees.go`, `companion/staffmoney.go` and `companion/phonegroupsui.go` | each has an entry in the dictionary |
| I18N-5 | The one when an NPC's words reach the HUD in Russian | the language `ru`, and a HUD surface from `companion/ui.go` showing an NPC's name and speech | the companion builds that surface | the speech is shown as it is, the name as `CYRNAME-2` states, and neither is queued for `tr()`'s AI translator. A game-line placeholder is no speech and follows `VANILLA-2` |
| I18N-6 | The one when another language is chosen | the language `de`, and a cache entry for a key the Russian dictionary has | the companion translates that key | the cache's German value, as before this change |

## Requirements

- With the language `ru`, the dictionary's value wins over the cache for every key the dictionary has, and the cache serves every key it lacks. Check: the tests named for `I18N-2`.
- The dictionary is loaded through a fork seam, without a change to `i18nLoadLocked`, and the cache keeps its format, its location and the entries it holds. Check: the tests named for `I18N-2`.
- The dictionary is served to the dashboard through `GET /api/i18n` like any cache entry, and works with no AI provider. Check: the tests named for `I18N-1`, and the probe's `ru-dictionary` check.
- The dictionary is valid JSON, has no empty value, and each value holds as many `#` as its key. Check: the tests named for `I18N-3`.
- The dictionary has an entry for every fixed string of the in-game UI: notices, the phone, the HUD from `companion/ui.go`, the settings page from `companion/gamesettings.go`, the hire, change and fire forms, the staff forms, `Allow?` and the phone's fixed rows. Check: the tests named for `I18N-4`.
- The dictionary has an entry for every fixed string of the dashboard (`companion/web/index.html`): its text and its `placeholder`, `title` and `data-tip` attributes. Check: the dashboard screenshots in Russian, which show no English fixed string.
- The HUD from `companion/ui.go` and the settings page from `companion/gamesettings.go` show the dictionary's Russian for their fixed strings, and send NPC speech and names to no `tr()` translator. A name is sent to an AI for its Cyrillic form only by the name writer of "Names in Cyrillic". Check: the tests named for `I18N-5`.
- Names of people, places and brands, and the name ViceNet, stay untranslated in the dictionary. Check: the tests named for `I18N-3`, for ViceNet.
- Text upstream keeps ASCII with `asciiOnly`, such as the phone roles, stays as it is. The `TALK - NAME` prompt follows `TEXT-8`. Check: `TestPitch` in `companion/pitch_test.go`, which tests `asciiOnly`.
- With a language other than `ru`, translation behaves as before this change. Check: the tests named for `I18N-6`.
- Every page of the dashboard in Russian, at a 1280-pixel-wide window and at its narrowest supported width, shows no clipped, overlapping or cut-off text. Check: the dashboard screenshots in Russian at both widths.

## Russian forms of text heuristics

These requirements cover `speechLabelRe` (`companion/actions.go`), `payWordRe` (`companion/buckmoney.go`) and `rpIntroRe` (`companion/rapport.go`). The Russian forms of further heuristics are under "Russian orders and values" and "How a conversation runs".

## Scenarios

| ID | Example | Given | When (actor and command) | Then (outcome, or "none") |
| --- | --- | --- | --- | --- |
| HEUR-1 | The one when an NPC labels its line in Russian | none | the companion strips the speech label from `Шёпотом: никому не говори.` | the line keeps `никому не говори.` and loses `Шёпотом:`, as `Whispering: don't tell anyone.` loses `Whispering:` |
| HEUR-2 | The one when the player pays with a bare number in Russian | none | the player says `Держи 500, это за помощь` | 500 is a payment |
| HEUR-3 | The one when a bare number in Russian is an address | none | the player says `Встретимся у дома 400 на Оушен-драйв` | no payment |
| HEUR-4 | The one when the player introduces themselves in Russian | none | the player says `Привет, меня зовут Алекс` | the companion notices a self-introduction |

## Requirements

- A Russian speech label from the same set of meanings as the English labels, such as `Шёпотом:`, `Тихо:` or `Сердито:`, is stripped from an NPC line. Check: the tests named for `HEUR-1`.
- A bare number right after a Russian word for paying, such as `держи`, `плачу`, `заплатил`, `перевёл` or `дам`, is a payment, and a bare number after any other word is not. Check: the tests named for `HEUR-2` and `HEUR-3`.
- A player line with `меня зовут`, `зови меня`, `зовите меня` or `моё имя` followed by a word is a self-introduction. Check: the tests named for `HEUR-4`.

## Voices and speech recognition in Russian

These requirements cover the language setting (`setLanguage` in `companion/i18n.go`) and the dashboard's note next to it.

## Scenarios

| ID | Example | Given | When (actor and command) | Then (outcome, or "none") |
| --- | --- | --- | --- | --- |
| VOICE-1 | The one when Russian is chosen with an English-only voice | the TTS engine `elevenlabs`, the ElevenLabs model `eleven_flash_v2` and the speech recognition provider `whisper_local` | the companion calls `setLanguage("ru")` | the TTS engine, the ElevenLabs model and the speech recognition provider are unchanged |

## Requirements

- With the language `ru`, where the selected TTS engine or model cannot speak Russian, the dashboard says so next to the language setting, naming the engine or model. Check: a dashboard screenshot with such a model selected.
- With the language `ru`, where the selected speech recognition cannot recognize Russian, the dashboard says so next to the language setting. Check: a dashboard screenshot with such a provider selected.
- Choosing a language switches no TTS engine, TTS model or speech recognition provider, and no local Whisper model the player chose. Where none was chosen, the default model follows the language. Check: the tests named for `VOICE-1`, `WHIS-6` and `WHIS-7`.

## Cyrillic in ViceNet's HUD

These requirements cover the Luau that `plugin/src/vicenet.cpp` writes for the HUD and the phone. An atlas is the glyph set of a font that `vise.ui.load_font` returns.

- A line that holds a character neither its font's atlas nor the remap draws, judged, in a line that holds a remapped letter, after the punctuation replacements and before any recoding, is drawn unrecoded in VISE's default font, and its width is measured in that font, so wrapping and fitting match what is drawn. Check: in game with the language `ru`, subtitles, overhead lines, the text box, the phone and notices show Cyrillic with no `?`.
- Whether an atlas draws Cyrillic is checked once per font handle, and a handle whose atlas draws Cyrillic draws every line in its own font, with no remap. Check: the in-game check of the line above, and a read of the Luau the plugin writes.
- `HSUB` stays as it is. Check: the diff of `plugin/src/vicenet.cpp`.
- `fit` and `tail` cut text on code point boundaries. Check: the tests named for `LUAU-2` and `LUAU-3`, and in game, a cut Russian line ends in a whole letter with no `?`.
- Typed keys are converted with the keyboard layout of the foreground window's thread, so the Russian layout types Cyrillic and the English layout types Latin. Check: in game, typing in the text box with each layout.
- Dead keys and AltGr behave as before this change. Check: in game, typing an accented letter through a dead key and a letter through AltGr in the text box.

## Controller bindings

A controller button is stored as its code, from `0xC3` to `0xD4`, in the existing key fields of `config.json`. The codes `0xC3` to `0xD2` are Windows' `VK_GAMEPAD_*` codes for those buttons. The PS button takes `0xD3` and the touchpad `0xD4`, codes Windows gives to left-stick directions that ViceNet never uses. A combination is one or more held buttons and a firing button. It is stored as the firing button's code in the low byte and the held buttons as an 18-bit mask in bits 12 to 29, where bit `12 + (code - 0xC3)` stands for the button with that code. The mask holds no bit for the firing button, and a controller binding sets none of the modifier bits `0x100`, `0x200` and `0x400`. Every stored value is below 2^31. An upstream build reads a combination as its firing button alone. A binding holds keys or buttons, never both.

| Code | Name |
| --- | --- |
| `0xC3` | Cross / A |
| `0xC4` | Circle / B |
| `0xC5` | Square / X |
| `0xC6` | Triangle / Y |
| `0xC7` | R1 / RB |
| `0xC8` | L1 / LB |
| `0xC9` | L2 / LT |
| `0xCA` | R2 / RT |
| `0xCB` | D-pad Up |
| `0xCC` | D-pad Down |
| `0xCD` | D-pad Left |
| `0xCE` | D-pad Right |
| `0xCF` | Options / Menu |
| `0xD0` | Create / View |
| `0xD1` | L3 / LS |
| `0xD2` | R3 / RS |
| `0xD3` | PS / Guide |
| `0xD4` | Touchpad |

A combination is named by its PlayStation names joined with ` + `, held buttons first in code order and the firing button last, then ` / `, then its Xbox names in the same order. A button with one name, such as `D-pad Up`, takes it on both sides.

## Scenarios

| ID | Example | Given | When (actor and command) | Then (outcome, or "none") |
| --- | --- | --- | --- | --- |
| PAD-1 | The one when every button is named | none | the companion calls `keyName` on each code from `0xC3` to `0xD4` | the name the table gives for it |
| PAD-2 | The one when push-to-talk is bound to Triangle | push-to-talk bound to `0xC6` | the plugin forwards `{"t":"key","vk":198,"down":true}`, then `{"t":"key","vk":198,"down":false}` | recording starts on the first and stops on the second |
| PAD-3 | The one when the settings row cycles to a button | a binding row on the in-game settings page | the player cycles it with `cycleKey` | it reaches `0xC6` |
| PAD-4 | The one when the plugin learns the bound button | push-to-talk bound to `0xC6` | the companion sends `KEYS` | the push-to-talk field is `198` |
| PAD-5 | The one when a combination is saved | the text box bound to L1 + Triangle | the companion saves `config.json` and loads it again | the binding is `131270` (`0xC6` with bit 17), and `keyName` gives `L1 + Triangle / LB + Y` |
| PAD-6 | The one when L1 + Triangle is pressed | the phone bound to L1 + Triangle and push-to-talk to Triangle | the player holds L1 and presses Triangle | the phone binding fires, and push-to-talk does not |
| PAD-7 | The one when Triangle is pressed alone | the bindings of PAD-6 | the player presses Triangle with L1 up | push-to-talk fires, and the phone binding does not |
| PAD-8 | The one when an extra button is held | the phone bound to L1 + Triangle | the player holds L1 and R1 and presses Triangle | the phone binding fires |
| PAD-9 | The one when a held button is released first | push-to-talk bound to L1 + Triangle | the player holds L1, presses Triangle, releases L1, then releases Triangle | recording continues after L1 is released, and stops when Triangle is released |
| PAD-10 | The one when VISE reads no controller | none | the apps script's status report says VISE reads no controller | the companion logs it, and the dashboard's state shows that no controller is read |
| PAD-11 | The one when a HUD hint names a button | push-to-talk bound to `0xC6` | the companion builds the HUD hint that names the push-to-talk key | the hint names `Triangle / Y` |
| PAD-12 | The one when the talk key is a combination | the talk key bound to L1 + Triangle | the companion sends `NPCKEY` | the field is `198` |
| PAD-13 | The one when two combinations tie | the phone bound to L1 + Triangle and push-to-talk to R1 + Triangle | the player holds L1 and R1 and presses Triangle | `keyIs` matches both bindings, and the companion runs push-to-talk, the one of the two it checks first |
| PAD-14 | The one when a keyboard binding has modifiers | the text box bound to Ctrl + Shift + N (`0x34E`) | the companion matches an N press with Ctrl and Shift held, then an N press with no modifier held, and calls `keyName` on the binding | the first matches, the second does not, and the name is `Ctrl+Shift+N`, as at `0d1ae59` |
| PAD-15 | The one when the touchpad and the PS button are combined | none | the companion saves the text box bound to Touchpad + PS, loads `config.json` again, and calls `keyName` on the binding | the binding is `536871123` (`0xD3` with bit 29), and the name is `Touchpad + PS / Touchpad + Guide` |
| PAD-16 | The one when the PS button is pressed with every other button held | every code from `0xC3` to `0xD2` and `0xD4` held | the player presses the PS button | the mask has bits 12 to 29 set except bit 28, the PS button's own, and the binding value it forms is below 2^31 |

## Requirements

- Every binding the dashboard offers, the talk key included, accepts a key, a key with modifiers, a controller button or a combination. Check: on the dashboard, binding push-to-talk to Triangle and the phone to L1 + Triangle with a DualSense.
- `keyName` and the dashboard's `keyLabel` name buttons and combinations as the table and the naming rule state. Check: the tests named for `PAD-1`, `PAD-5` and `PAD-15`, and the dashboard check of the line above.
- `keyIs` matches a button binding on that button's press and release events. Check: the tests named for `PAD-2`.
- `bindKeys` holds every code from `0xC3` to `0xD4`, so the in-game settings rows cycle through single buttons as well as keys, and a row whose binding is a combination shows its name. Check: the tests named for `PAD-3`.
- The held-button mask has a bit for each of the 18 codes, and every binding value it forms is below 2^31. Check: the tests named for `PAD-15` and `PAD-16`.
- The plugin reads a binding's held buttons from the 18-bit mask and handles the PS button and the touchpad as firing buttons. Check: a read of the diff of `plugin/src/vicenet.cpp`, and in game, the PS button and the touchpad bound alone and in a combination.
- `KEYS` keeps its format and carries each stored binding value. `NPCKEY` keeps its format and carries the low byte of the talk binding, its firing button. Check: the tests named for `PAD-4` and `PAD-12`.
- The encoding of keyboard bindings already in `config.json` is unchanged. Check: the tests named for `PAD-14`.
- A combination fires when its firing button goes down while every held button of its mask is down, whatever other buttons are down, and ends when its firing button is released. Check: the tests named for `PAD-6`, `PAD-8` and `PAD-9`.
- Of the bindings one press completes, only those with the most buttons match. Where two such bindings have the same count, both match, and the companion runs the first in its own order, as it does for two actions bound to one key. Check: the tests named for `PAD-6`, `PAD-7` and `PAD-13`, which check the match. Which of two tied bindings runs has no automated check.
- Push-to-talk on a button or combination stops on the firing button's release, as it does for a key. Check: the tests named for `PAD-2` and `PAD-9`.
- A Luau script the plugin writes reads the controller through `vise.input.pad_*` each tick, the PS button by VISE's name `PS` and the touchpad by `TOUCHPAD` included, and emits the event `vicenet_pad` with the payload `{ vk = <code>, down = <bool> }` on each button's press and release. Check: a read of the Luau the plugin writes, and in game, push-to-talk on Triangle.
- The plugin subscribes to those events where VISE reports the `"events"` capability, and turns every button's press and release, bound or not, into the key event a key gives, through a path into its key ring that is safe for a second producer. Check: in game, push-to-talk on Triangle, and the build of the plugin.
- A button or combination bound to the text box starts capturing typed keys at once, as the keyboard key does. Check: in game, keys typed right after the button arrive in the text box.
- The text box, its menu and its forms, `Hire NPC` and `Edit NPC Job` among them, are worked with the keyboard only, and no controller button moves, picks or confirms there. Check: in game, `Edit NPC Job` is filled in and saved with the keyboard.
- Push-to-talk on a button starts and stops within two frames of the press and the release. Check: in game, holding Triangle records and releasing it sends with no word lost at either end, and the delay the report gives.
- Without VISE 0.5.0 or later, without the `"events"` capability or without a controller, every keyboard binding works as before this change. Check: in game with the controller unplugged, and the tests named for `PAD-14`.
- The companion learns from the apps script's status report whether VISE reads a controller, and logs it. Check: the tests named for `PAD-10`.
- The dashboard says next to a controller binding that the game still sees every bound button, and, where VISE reads no controller, that none is read. Check: a dashboard screenshot of the keybind section.
- While a keybind button listens, the dashboard reads the browser's standard Gamepad mapping, maps each button to its code, button 16 to the PS button and button 17 to the touchpad included, and turns buttons pressed together into a combination when one of them is released, with the last one pressed as the firing button. Check: on the dashboard, holding L1 and pressing Triangle while the phone's keybind button listens gives `L1 + Triangle / LB + Y`.
- A listening keybind button says `Press a key, a key combination, a controller button or a button combination`. Check: a dashboard screenshot of the keybind section.
- A HUD hint that names a bound key names a bound button or combination the same way. Check: the tests named for `PAD-11`.
- Every new UI string has an entry in the reviewed Russian dictionary. Check: the tests named for `I18N-4`, and the dashboard screenshots in Russian.

## Select choices saved in any language

These requirements cover the select settings: `default_tone`, whose options are the values for which `normTone` in `companion/tone.go` returns a tone; `speaker_strictness`, whose options are `chatty`, `balanced` and `strict`; and each Plugin Hub setting of type `select`, whose options are its `Options`. A translation of an option is the reviewed dictionary's value for it, or the value any `i18n\<code>.json` cache holds for it. A `default_tone` value is an option where `normTone` returns a tone for it. A value of another select setting is an option where it equals one exactly. A value matches a translation where the two are equal after case folding and trimming surrounding spaces. A stored choice is a select setting's value in `config.json`.

## Scenarios

| ID | Example | Given | When (actor and command) | Then (outcome, or "none") |
| --- | --- | --- | --- | --- |
| CHOICE-1 | The one when Settings are saved in Russian | the language `ru`, `default_tone` `sarcastic` and `speaker_strictness` `strict` | the player opens the dashboard's Settings and saves them without a change | `config.json` holds `sarcastic` and `strict` |
| CHOICE-2 | The one when a plugin's settings are saved in Russian | the language `ru`, and the `intel` plugin's `pick_close` `Only near home/work` | the player opens the plugin's settings in the Plugin Hub and saves them without a change | `config.json` holds `Only near home/work` |
| CHOICE-3 | The one when the companion starts with the user's stored labels | `config.json` holds `"language": "ru"`, `default_tone` `нейтрально`, `speaker_strictness` `сбалансированный`, the `intel` plugin's `pick_close`, `pick_friends` and `pick_acq` `Предпочитать рядом с домом/работой` and its `pick_enemies` and `pick_gang` `Где угодно`, with those labels in the cache `i18n\ru.json` | the companion starts | `GET /api/settings` gives `neutral` and `balanced`, `GET /api/fw/plugins` gives `Prefer near home/work` for the first three and `Anywhere` for the last two, and `config.json` holds those values |
| CHOICE-4 | The one when the cache's translation differs from the dictionary's | `default_tone` `нейтральное`, the cache's translation of `neutral`, while the dictionary gives `нейтрально` | the companion starts | `default_tone` is `neutral` |
| CHOICE-5 | The one when a save carries a stored label | the language `ru` | a client sends `POST /api/settings` with `speaker_strictness` `строгий`, the translation of `strict`, then `POST /api/fw/plugins/intel` with `pick_gang` `Где угодно` | `config.json` holds `strict` and `Anywhere` |
| CHOICE-6 | The one when a valid value is stored | `default_tone` `sarcastic` | the companion starts, and a client saves the settings unchanged | `default_tone` stays `sarcastic` |
| CHOICE-7 | The one when a stored value matches nothing at start | `default_tone` `zzz`, which is no tone and no translation of one | the companion starts | `default_tone` is `neutral`, and `ViceNet.log` holds a line naming `default_tone` and `zzz` |
| CHOICE-8 | The one when a save carries a value that matches nothing | `speaker_strictness` `balanced` | a client sends `POST /api/settings` with `speaker_strictness` `zzz`, then `POST /api/fw/plugins/intel` with `pick_gang` `zzz` | each gets HTTP 400 with an error naming the setting, and `config.json` is unchanged |
| CHOICE-9 | The one when a category filter is used in Russian | the language `ru` | the player picks a category in the knowledge, ped or vehicle filter | the list shows the entries of that category |
| CHOICE-10 | The one when a stored strictness other than balanced is a label | `config.json` holds `"language": "ru"` and `speaker_strictness` `строгий`, the translation of `strict` in the cache | the companion starts | `speaker_strictness` is `strict`, and `config.json` holds `strict` |
| CHOICE-11 | The one when a stored tone differs from a tone key in case | `default_tone` `Sarcastic` | the companion starts, and a client saves the settings unchanged | `default_tone` stays `Sarcastic` |

## Requirements

- Before the dashboard's translation walker changes the text of an `<option>` that has no `value` attribute, the option gets its English text as its value, so a select reports the same value in every language. Check: the headless browser check of `CHOICE-1`, `CHOICE-2` and `CHOICE-9`.
- A stored choice that is no option and matches the translation of exactly one option becomes that option when the companion starts, and `config.json` holds the option after the start. Check: the tests named for `CHOICE-3` and `CHOICE-4`, and the probe's `ru-choices` check.
- `POST /api/settings` and `POST /api/fw/plugins/{id}` turn a select value that is no option and matches the translation of exactly one option into that option before they store it. Check: the tests named for `CHOICE-5`.
- A stored choice that is an option stays as it is. Check: the tests named for `CHOICE-6` and `CHOICE-11`.
- At start, a stored choice that is no option and matches the translation of no option, or of more than one, becomes the setting's default, and `ViceNet.log` gets one line naming the setting and the old value. Check: the tests named for `CHOICE-7`.
- A save that carries a select value that is no option and matches the translation of no option, or of more than one, gets HTTP 400 with an error naming the setting, and stores nothing. Check: the tests named for `CHOICE-8`.
- The repair runs before `loadConfig` checks `speaker_strictness`, so a stored translation of `chatty` or `strict` is kept and not reset to `balanced`. Check: the tests named for `CHOICE-10`.

## Russian at full size in ViceNet's HUD and phone

These requirements cover the Luau that `plugin/src/vicenet.cpp` writes and the font file it writes. The remap font is `scripts\vicenet_fonts\vicenet_ru.ttf`, written beside `vicenet.ttf`. A remapped letter is one of `А` to `я`, `Ё` and `ё`. A recoded line is a line whose remapped letters are replaced by the code points U+00C0 to U+00FF in CP1251 order, `Ё` by U+00A8 and `ё` by U+00B8.

## Scenarios

| ID | Example | Given | When (actor and command) | Then (outcome, or "none") |
| --- | --- | --- | --- | --- |
| FONT-1 | The one when the remap font is written | a TrueType font with a (3,1) format-4 `cmap` | the plugin's cmap writer copies it | the copy passes VISE's `inspect_sfnt_font_header`, and through `imstb_truetype.h` U+00C6 draws the glyph of U+0416 and U+0041 draws the glyph of `A` |

## Requirements

- The plugin writes the remap font with the bytes of `vicenet.ttf` plus one appended (3,1) format-4 `cmap` table built from the source font's own format-4 table, with the table directory's `cmap` record pointing to the new table, and with U+00A8, U+00B8 and U+00C0 to U+00FF mapped to the glyphs of `Ё`, `ё` and `А` to `я`. Check: the tests named for `FONT-1`.
- In a line that holds a remapped letter, the Luau first replaces `…` with `...`, `—` and `–` with `-`, `„`, `“` and `”` with `"`, and `’` with `'`, and judges the line for the fallback only after that. `«` and `»` are Latin-1 and stay. Check: a read of the Luau the plugin writes.
- A line that holds a remapped letter and, after those replacements, no character outside the font's atlas and the remapped letters, drawn with a font whose atlas lacks Cyrillic, is recoded once and drawn and measured with a remap font handle at the size Latin text gets in the same place: the snapped `HSIZES` size in the HUD and the phone's text size in the phone. Check: in game with the language `ru`, Russian and Latin text in one panel are the same size.
- A line with no remapped letter is drawn as before this change. Check: a read of the Luau the plugin writes, and in game, Latin subtitles unchanged.
- The plugin loads a remap font handle only for a size that is drawn, and loads no font past VISE's 32-font cap. Check: a read of the Luau the plugin writes.
- A Latin-1 letter such as `é` inside a recoded line draws as the Cyrillic letter in its slot. This is a known limit. Check: a read of the Luau the plugin writes.

## The pause-menu page

These requirements cover the `ViceNet Settings` row that the plugin registers in the game's pause menu through VISE's pause menu API, and the companion's settings menu that it opens over the paused game, as upstream 2.1.81 built it. VISE 0.9.0 never calls the row's select callback (VISE #357). VISE 0.9.1 fixes it and keeps ABI 1.10. `PAUSE-4` and `PAUSE-5` belong to issue #200, and `PAUSE-6` to issue #201. From VISE 0.9.8 on, a row registered with the flag `VISE_PAUSE_ENTRY_FLAG_TOP_LEVEL`, value 1, has its own place in the pause menu, and a row without it stands on the page behind `VISE Plugins`. VISE 0.9.7 and older refuse the flag with `VISE_ERR_INVALID_ARG`. VISE has room for four plugin rows in the pause menu itself and answers a fifth with `VISE_ERR_OUT_OF_MEMORY`.

| Message | Direction | Format | Sent |
| --- | --- | --- | --- |
| `PAUSELABEL` | companion to plugin | `PAUSELABEL\t<label>`, the label as `hudText` gives it, in UTF-8, at most 255 bytes, cut on a code point boundary | with `KEYS`, on connect and on every config change |
| `KITWORDS` | companion to plugin | `KITWORDS\t<Select>\x1F<Exit>\x1F<Back>\x1F<On>\x1F<Off>`, each word as `hudText` gives it: Russian with the language `ru`, English otherwise | with `PAUSELABEL` |

## Scenarios

| ID | Example | Given | When (actor and command) | Then (outcome, or "none") |
| --- | --- | --- | --- | --- |
| PAUSE-1 | The one when the label is sent in Russian | the language `ru` | the companion sends the game settings | it sends `PAUSELABEL` with `Настройки ViceNet` and `KITWORDS` with the dictionary's five words |
| PAUSE-2 | The one when the label is sent in English | the language `en` | the companion sends the game settings | it sends `PAUSELABEL` with `ViceNet Settings` |
| PAUSE-3 | The one when the toasts show in Russian | the language `ru` | the player switches ViceNet AI off and on | the toasts show the dictionary's Russian |
| PAUSE-4 | The one when the row gets its own place | a host that knows the flag | the plugin runs its first tick, and then gets a Russian `PAUSELABEL` with the pause menu closed | the row is registered with flags 1 on the first tick and not before it, and again with flags 1 and the Russian label. Each registration takes one call |
| PAUSE-5 | The one when the host refuses a row of its own | in turn, a host that answers flags 1 with `VISE_ERR_INVALID_ARG`, and one that answers them with `VISE_ERR_OUT_OF_MEMORY` | as in PAUSE-4 | each of the two registrations is tried with flags 1, then once with flags 0, and the row is registered. With each host, and with that of PAUSE-4, a select then sends `open_settings`, and `PAUSEPAGE 0` returns to the row |
| PAUSE-6 | The one when the settings page is read in Russian | the frame the companion makes for the settings page, in the language `ru`, and the HUD script the plugin writes. In a second case, a line with each of the ten characters `HSUB` replaces, beside Russian letters | the probe's `count_steps` counts the steps in which the script reads the frame, and the script reads the line | fewer than 120000 steps, and more than 120000 with the early return of `hclean` as upstream 2.2.25 has it. In the second case each of the ten characters is replaced as `HSUB` says, and the Russian letters are unchanged |

## Requirements

- On select with the companion connected, the plugin calls `set_pause_page_active` for its row with `1` and the companion opens its settings menu over the paused game. Check: in game on VISE 0.9.1 or later, the row opens the settings menu.
- While that menu is open, the row's `on_command` handler consumes every pause menu command. Check: in game on VISE 0.9.1 or later.
- When that menu closes, the companion sends `PAUSEPAGE 0` and the plugin calls `return_to_pause_entry` for its row. Check: in game on VISE 0.9.1 or later, closing the menu comes back to the row.
- The companion sends the row's label as `hudText("ViceNet Settings")` in `PAUSELABEL`. Check: the tests named for `PAUSE-1` and `PAUSE-2`.
- Where the label differs from the registered one, the plugin unregisters the row and registers it again with the new label on a script tick while the pause menu is closed and the row's menu is not open. The row may then move below other mods' rows. Check: in game, `Настройки ViceNet` shows in the pause menu with the language `ru`.
- ViceNet's Luau shows the five `KITWORDS` in place of VISE ui_kit's `Select`, `Exit`, `Back`, `On` and `Off` on ViceNet's page, and VISE is unchanged. Check: the tests named for `PAUSE-1`, and in game, the page's buttons in Russian.
- The toasts `ViceNet AI on` and `ViceNet AI off: no AI calls until you switch it back on` have entries in the reviewed dictionary. Check: the tests named for `PAUSE-3`.
- The plugin registers its row with the flag for a place of its own, and where VISE answers with anything but `VISE_OK`, once more without the flag. Both hold for the registration with a new label too. The first registration is on the first script tick, since a row that exists while VISE starts makes VISE keep its overlay. Check: the tests named for `PAUSE-4` and `PAUSE-5`, and in game on VISE 0.9.8 or later, the row stands in the pause menu itself and opens the settings menu, in Russian too.
- The HUD script reads the settings page in Russian within VISE's 120000 steps for one callback, and replaces the same ten characters as before. Check: the tests named for `PAUSE-6`, and in game with the language `ru`, the settings menu shows after a select.

## The phone with a controller

These requirements hold in both phone versions: `native`, drawn on the game phone from `APPPHONE`, and `standalone`, ViceNet's own panel. A controller code reaches `uiKey` as a key code from `0xC3` to `0xD4`. A suggestion is a reply the phone offers the player in a conversation. A job is a quest of `companion/quest_manager.go`: a contact offers it in a text, and it has one or more steps. A waiting offer is a job with the status `pending`. Its answers are `Accept`, `Deny` and `Deny (Silent)`, in this order. Offers come in one-person conversations only. The stored name of a place is the name ViceNet keeps in saves, actions and searches. Its Russian name is the one `companion/fork_places_ru.json` gives it, taken from the texts of the Russian game. Where a scenario or a requirement speaks of a place's Russian name, it means a place that has one. `PHONE-33`, `PHONE-34` and `PHONE-39` belong to issue #231, and `PHONE-35` to `PHONE-38` to issue #232.

| Button | Contact list and other lists | A conversation | A conversation with a waiting offer and an empty message field |
| --- | --- | --- | --- |
| D-pad Up, D-pad Down | move the cursor | pick a suggestion | pick an answer |
| Cross | open, or press the row | send the message field where it holds text, else the picked suggestion | give the picked answer |
| Circle | go back, or close the phone on its first page | clear the message field where it holds text, else go back | go back |
| Square | remove a contact, with two presses as Delete does | ask for new suggestions, unless an offer waits | none |
| L1, R1 | none | scroll the conversation up and down | scroll the conversation up and down |
| D-pad Right | open a group's settings | open the group's settings, in a group conversation | none |

| Message | Direction | Format | Sent |
| --- | --- | --- | --- |
| `APPPHONE` contact item | companion to plugin | fields are counted from 1, the item kind being field 1; the item `c` or `C` gains a seventh field, `1` while the contact is typing and `0` otherwise | in every `APPPHONE` |
| `APPPHONE` suggestion item | companion to plugin | an item of the new kind `s`, or `S` for the picked one, whose field 2 is the suggestion's text, after the conversation's last message item; the native view's `drawThread` draws it as a selectable row above the text bar, since it draws every unknown kind as a message bubble | in `APPPHONE` while a conversation is open and suggestions are ready |
| `APPPHONE` answer item | companion to plugin | the suggestion item, `S` for the picked answer and `s` for the others, whose field 2 is the answer's text in the chosen language | in `APPPHONE` in place of the suggestions, while the conversation has a waiting offer and the message field is empty |
| `APPPHONE` job item | companion to plugin | the item `q`, whose field 2 is the job card's lines joined with ` · ` and whose field 3 is always `0`, so the plugin draws no answers of its own | in `APPPHONE` after the message that offers the job |
| `PHONECTL` | companion to plugin | `PHONECTL\t1` when ViceNet's phone opens and `PHONECTL\t0` when it closes | in either version |

Short notes, with the English that upstream's `shortInPerson` gives. The people are `Ana Ruiz` and `Lucia Caminos`, whose name forms are `Ана Руис` and `Лусия Каминос`. A note without a day or a time ends after the place.

| What the stored note says | English | Russian |
| --- | --- | --- |
| a chance meeting at `Landmark: at Dunk's Trailer`, `(Mon 01:54)` | `Ran into each other · Dunk's Trailer · Mon 01:54` | `Случайная встреча · Dunk's Trailer · Пн 01:54` |
| a planned meeting at `Landmark: about 300 m from Ocean Beach`, `(Sun 23:05)` | `Met up · near Ocean Beach · Sun 23:05` | `Встреча, как договаривались · рядом с Оушен-Бич · Вс 23:05` |
| a visit at `Street: 5th Street (near Ocean Drive)`, `(07:00)` | `Ana Ruiz came over to see Lucia Caminos · 5th Street` | `Визит: приходит Ана Руис, принимает Лусия Каминос · 5th Street` |
| a ride at `Area: Vice City, Bayside`, `()` | `Ana Ruiz picked Lucia Caminos up · Vice City, Bayside` | `Поездка: везёт Ана Руис, едет Лусия Каминос · Вайс-Сити, Бэйсайд` |
| the same ride with a player who has no name | `Ana Ruiz picked the player up · Vice City, Bayside` | `Поездка: везёт Ана Руис, едет игрок · Вайс-Сити, Бэйсайд` |
| a chance meeting with no place label, `(Mon 01:54)` | `Ran into each other · Mon 01:54` | `Случайная встреча · Пн 01:54` |
| a chance meeting at `Landmark: about 300 m from The Very Long Named Shopping Center of Port Gellhorn`, `(Mon 01:54)` | `Ran into each other · near The Very Long Named Shopping Cente… · Mon 01:54` | `Случайная встреча · рядом с The Very Long Named Shopping Cente… · Пн 01:54` |

Green action lines about a place, with `#` for a number. In the first two, `{1}` is a place. In the fourth, it is what the stored line has in its brackets, translated by the last two rows where it has their form.

| Stored | With the language `ru` |
| --- | --- |
| `GiveDirections: {1} (on your map)` | `На карте: {1}` |
| `GiveDirections: {1} (not a place the game knows)` | `Метки нет, игра не знает такого места: {1}` |
| `Sent their location` | `Точка на карте` |
| `Sent their location ({1})` | `Точка на карте: {1}` |
| `about # m from {1}` | `примерно # м, ориентир: {1}` |
| `about # m from {1}, {2}` | `примерно # м, ориентир: {1}, {2}` |

## Scenarios

| ID | Example | Given | When (actor and command) | Then (outcome, or "none") |
| --- | --- | --- | --- | --- |
| PHONE-1 | The one when the contact list is worked with a controller | each phone version, the contact list open with three contacts | the player presses D-pad Down, Cross, then Circle | the cursor moves to the second contact, its conversation opens, and the list shows again |
| PHONE-2 | The one when a contact is removed with Square | each phone version, the contact list open | the player presses Square twice on a contact | the contact is removed, as with two presses of Delete |
| PHONE-3 | The one when a conversation is scrolled | each phone version, a conversation longer than the screen | the player presses L1 | the conversation scrolls up, as with the keyboard's Up |
| PHONE-4 | The one when a group's settings are opened | each phone version, a group selected in the list | the player presses D-pad Right | the group's settings open |
| PHONE-5 | The one when a conversation opens with an AI provider | a stub `chat` for the `meta` role that returns three replies, and a last text that names no place | the player opens a conversation | the companion asks `meta` once, with `langNote()` in the prompt, and the phone shows the three replies |
| PHONE-6 | The one when a suggestion is sent | PHONE-5's suggestions, in a one-person conversation and then in a group conversation | the player presses D-pad Down and Cross | the second suggestion goes through `playerTexts` in the first, and through `playerTextsGroup` in the second |
| PHONE-7 | The one when a new message arrives | PHONE-5's suggestions | a new text from the contact arrives in the conversation | the companion asks `meta` again, and shows no suggestion until the answer arrives. Where the new text names a place, `PHONE-36` says which suggestions show then |
| PHONE-8 | The one when new suggestions are asked for | PHONE-5's suggestions | the player presses Square in the conversation | the companion asks `meta` again |
| PHONE-9 | The one when there is no AI provider | no AI provider | the player opens a conversation | no suggestion shows, and no AI call is made |
| PHONE-10 | The one when a reply is dictated | push-to-talk bound, a conversation open, and a stub recognizer that returns `I'm on my way` | the player holds and releases push-to-talk, then presses Cross | the message field holds `I'm on my way` after the release, no nearby NPC hears it, and Cross sends it |
| PHONE-11 | The one when a dictated reply is cleared | PHONE-10 after the release | the player presses Circle | the field is empty and the conversation stays open |
| PHONE-12 | The one when Russian times are shown | the language `ru`, and messages from 15:04 today and from 15:04 two days ago | the phone shows their stamps | the stamps use the 24-hour clock, such as `Сегодня, 15:04`, with no `AM` or `PM` |
| PHONE-13 | The one when the phone shows its fixed rows in Russian | the language `ru` | the companion builds the contact list, the group page, the add-number page and a conversation in each version | `+ New group`, `+ Add contact by number`, `Archived chats (#)`, `< Back to messages`, `typing...`, `Name: (type a name)`, `Phone number`, `Text message`, `You: `, `Meeting at ...`, `Save failed` and `Saved: ...` show in Russian, uncut |
| PHONE-14 | The one when a contact's subtitle is shown in Russian | the language `ru`, and a contact whose label is `Bartender` and whose relation level is `met once` | the phone shows the contact | the subtitle is the Russian of both parts, and the stored relation level is still `met once` |
| PHONE-15 | The one when the native view marks typing | a contact that is typing | the companion builds `APPPHONE` | the contact item's seventh field is `1` |
| PHONE-16 | The one when the phone is opened from the tile while open | ViceNet's phone open in a conversation | the player taps the ViceNet tile on the game phone | the conversation stays open and is drawn on the game phone |
| PHONE-17 | The one when a controller is reported | the apps script's status report says VISE reads a controller | the companion builds the contact list's hint | the hint names `Cross` and `Circle` and no keyboard key |
| PHONE-18 | The one when a character of the game's story gives their number | the player is Jason, and `Lucia Caminos`, a protected person with a game character hash and no ViceNet ID, is near | Lucia gives her number, then the companion saves and loads its people and relations | the contact list holds Lucia before and after, and a text to `Lucia Caminos` is delivered |
| PHONE-19 | The one when the player switches to a contact | the contact list holds Lucia, and Jason has given his number too | the player is Jason, then Lucia. In a second case, the player is Jason, and a person with a ViceNet ID and the name `Lucia Caminos` is a contact too | the list never holds the character the player controls, and no text to them is accepted. In the second case, one `Lucia Caminos` is listed, the one with the ViceNet ID |
| PHONE-20 | The one when a story character could be asked to come over | PHONE-18 | the companion lists the phone actions for Lucia, a meeting with her is asked for through the API, and the Game Master picks who texts | `MeetPlayer`, `VisitPlayer`, `PickUpPlayer` and `GroupMeet` are not offered, the meeting is refused, and the Game Master is not offered Lucia |
| PHONE-21 | The one when the suggestions are cut at the token limit | the `meta` role with the limit it ships with, then with 400, and a stub `meta` that returns two replies and part of a third with `finish_reason` `length` | the player opens a conversation | the request's `max_tokens` is 1024, then 400, no suggestion shows, and `meta` is not asked again until a new text from the contact or a note arrives, or the player presses Square |
| PHONE-22 | The one when the player has texted and nobody has answered | PHONE-5's suggestions, then a text from the player and a note after it | the player presses D-pad Down, waits, presses Square, and then the contact answers | no suggestion shows and `meta` is not asked while the player waits, Cross has nothing to send, Square asks `meta` once and its suggestions show, and the answer asks `meta` once more |
| PHONE-23 | The one when a conversation holds the note of a meeting in person | the language `ru`, and as the newest note, in turn, the notes of the table "Short notes", stored in the long English form | the phone shows the conversation, opened from the tile, on the native panel and in the standalone version. In a second case the language is `en` | the note shows as the table's Russian, and as its English in the second case. An older note of a meeting does not show. The stored notes are unchanged |
| PHONE-24 | The one when the note is the newest entry | in turn, each note of the table "Short notes" as a contact's newest entry | the phone shows the contact list in the language `ru`, then in `en` | the contact's line starts with the table's Russian in `ru` and with its English in `en`, up to where the list cuts a line |
| PHONE-25 | The one when a conversation holds any other note | the language `ru`, and in turn, each as the newest note and with no comma in the name of its place, a note of a death, of what happened in person, of a planned meeting, visit or ride, of a plan or a meeting that didn't happen, of a plan called off, of a late contact, and of a group that is made, renamed, or gains or loses a person. In a second case, the contact's own message `My dog died.` | the phone shows the conversation and the contact list | each note is in Russian in both, with 24-hour times, and its group name and the written summary are unchanged, except that each place in them has its Russian name, that the summary is cut to its first sentence and to 90 characters, as upstream cuts it, and that the place where the player is reads `рядом с вами`. The contact's message is unchanged in both |
| PHONE-26 | The one when a conversation with a waiting offer is opened | each phone version, the languages `ru` and `en`, a stub `chat` for the `meta` role as in PHONE-5, and a conversation with a waiting offer | the player opens the conversation | the three answers show once each, as rows in the chosen language, with `Accept` picked. No suggestion shows, and `meta` is not asked |
| PHONE-27 | The one when an offer is answered with a controller | PHONE-26, with a new offer each time | the player presses Cross. In a second case D-pad Down and Cross, in a third D-pad Down twice and Cross, in a fourth D-pad Down, D-pad Up and Cross, in a fifth D-pad Up and Cross, and in a sixth D-pad Down three times and Cross | the job gets the decision `accept`, `deny`, `deny_silent`, `accept`, `accept` and `deny_silent`, once each. No suggestion is sent |
| PHONE-28 | The one when Square is pressed on a waiting offer | PHONE-26 | the player presses Square | `meta` is not asked, the picked answer stays, and the offer still waits |
| PHONE-29 | The one when the player writes a text while an offer waits | PHONE-26, and `Сколько платишь?` in the message field | the player presses Square, then Cross. In a second case, the player presses Circle | while the field holds text, neither the answers nor suggestions show, and `meta` is not asked. The text is sent through `playerTexts` in the first case, and the field is empty in the second. The offer still waits, and its answers show again, in both |
| PHONE-30 | The one when the hint names how to answer | PHONE-26, with a controller reported as in PHONE-17, then with none | the companion builds the conversation's hint | with a controller, the hint names the D-pad to pick, `Cross` to choose, `L1/R1` to scroll and `Circle` to go back, and no keyboard key. With none, it names the keys of PHONE-31. Both are in the chosen language |
| PHONE-31 | The one when an offer is answered with the keyboard | PHONE-26 | the player presses Right and Enter. In a second case, Left and Enter, and in a third, Right three times and Enter | the job gets `deny`, then `deny_silent`, then `accept` |
| PHONE-32 | The one when the offer no longer waits | PHONE-26, and the contact's text is the newest message | the player picks `Deny (Silent)`. In a second case, the offer expires with the conversation open | the answers are gone, `meta` is asked once, and its suggestions show |
| PHONE-33 | The one when a text names a place | the language `ru`, then `en`, and a conversation with a text, a note, a green line and a job card that hold a stored name with a Russian one, and a text that holds the Russian name `Склад Paper Boys`. The green line has, in turn, each form of the table "Green action lines". The note is, in turn, a long one and the newest in-person one, which is shown short, with a name over 40 characters, a name over 35 after `near `, and a name with a bracket | the phone shows the conversation and the contact list | with `ru` each shows the Russian name of that very place, cut only where the short form cuts it, a longer place name that holds it stays whole, the Russian name in the text is unchanged, and the stored conversation is unchanged. Each green line has the table's Russian, also where the AI's action named the place by its Russian name. With `en` nothing changes |
| PHONE-34 | The one when a contact writes a text | the language `ru`, and a request that names two places with a Russian name and none of the others | the companion asks for a one-person text, a group text, a quest text, a text from the player's own workplace and a Game Master's text, then for the suggestions, and then for a job the AI writes | each request for a text or for the suggestions ends with the pairs of those two places only, and the action keeps the stored name. The request for the job has no pairs |
| PHONE-35 | The one when a marker is set by name | every stored name on the list of places as `main()` loads it, and a Russian name in three grammatical cases | the companion looks the place up | the place has that name, and is the nearest where the list has several. A stored name wins over an equal Russian one |
| PHONE-36 | The one when the contact's last text names a place | the language `ru`, three suggestions from the `meta` role, and in turn a whole name, the first two words of a name, a general word after a preposition, a one-word Russian name with and without its capital letter, a text with no place, a planned meeting, and a group conversation. In a second case the language is `en`. In a third, a text holds a whole name and the role gives one suggestion, then none | the player opens the conversation | the first suggestion is the AI's, and the second and third are `Это где?` and `Дай метку на карте`, with `Куда ехать?` as the second for the planned meeting. The word without its capital letter, the text with no place, the group and the language `en` keep the AI's three. The one suggestion has the two questions after it, and with none nothing shows |
| PHONE-37 | The one when a marker is asked for again | the suggestion `Дай метку на карте` sent twice within 10 minutes, and answers in turn with a location, with directions, with directions to a made-up place, with no action and with a refusal. For the made-up place and for no action, in turn, the answer names a place, only the contact's last text names one, neither does and a meeting is planned, and none of these holds. A pin follows a person the whole time | the contact answers | the marker is set each time, and not after the refusal. It stands at the place of the location or the directions, and in the other cases at the place the answer names, at the last text's place, at the planned meeting and at the contact. The green line then has the form for a marker on the map, or for the contact's location. A marker set to a place ends the pin, and one set to the contact ends a pin that follows anyone else. The same request in the player's own words keeps the 10-minute rule |
| PHONE-38 | The one when the game does not know the place | the language `ru`, and directions to a made-up place in answer to a text in the player's own words | the contact answers | the green line reads `Метки нет, игра не знает такого места:` and the name, and no marker is set |
| PHONE-39 | The one when the names file is checked | `fork_places_ru.json` | the tests run | each key is a name the companion loads: a place, a street, a district or a part of an address in `locations.txt`. No value is empty or starts or ends with a space. No key or value is a person's name in the mod's lists |

## Requirements

- In both versions, the controller buttons work the phone's pages as the button table states, and the keyboard works them as before this change. Check: the tests named for `PHONE-1`, `PHONE-2`, `PHONE-3` and `PHONE-4`.
- In a conversation, the phone offers three suggestions written by the `meta` role in the chosen language, from the context the NPC's own reply gets: the history, the contact's relation, open plans and meet-ups, and what the NPC last asked. In the cases of `PHONE-36`, two of them give way to questions. Check: the tests named for `PHONE-5` and `PHONE-36`.
- Where the conversation has no waiting offer, the phone asks for suggestions on Square, and, unless the last text of the conversation, notes aside, is the player's own, when the conversation opens and after each new message. It keeps them per conversation until a new message arrives, and shows none while it waits. Check: the tests named for `PHONE-5`, `PHONE-7`, `PHONE-8` and `PHONE-22`.
- Cross sends no suggestion that the phone does not show. Check: the tests named for `PHONE-22`.
- In a conversation with a waiting offer and an empty message field, both phone versions show the three answers in place of the suggestions, with `Accept` picked first, and the controller works them as the button table states. The D-pad's pick stops at the first and the last answer. While an offer waits, no suggestion shows or is asked for, by Square or otherwise, whatever the message field holds. Check: the tests named for `PHONE-26`, `PHONE-27`, `PHONE-28` and `PHONE-29`, and in game, an offer answered with the D-pad and Cross.
- While the message field holds text, a waiting offer changes nothing about how a text is written, sent or cleared. Check: the tests named for `PHONE-29`.
- Left, Right and Enter answer a waiting offer from the keyboard, where the message field is empty. Left and Right wrap around at the ends of the answers. Check: the tests named for `PHONE-31`.
- Once the offer no longer waits, suggestions are shown and asked for as in any conversation. Check: the tests named for `PHONE-32`.
- A sent suggestion goes through the function typed text goes through. Check: the tests named for `PHONE-6`.
- With no AI provider, no suggestion shows and no call is made for one. Check: the tests named for `PHONE-9`.
- An answer that stopped at the token limit gives no suggestion. The phone asks for at least 1024 tokens where the `meta` role has the limit it ships with, and keeps any other `max_tokens` of 300 or more. Check: the tests named for `PHONE-21`.
- In a conversation, push-to-talk puts the recognized text into the message field and talks to no NPC. Cross sends it, Circle clears it, and typing on the keyboard works as before. Check: the tests named for `PHONE-10` and `PHONE-11`.
- The phone's hints name controller buttons while the companion reports a controller, and keys otherwise, the hint for a waiting offer included. Check: the tests named for `PHONE-17` and `PHONE-30`.
- With the language `ru`, phone stamps and the phone's clock use the 24-hour clock. Check: the tests named for `PHONE-12`.
- The phone's fixed rows, labels, relation levels, clock and stamp forms have entries in the reviewed dictionary, and the native view translates every field it shows. Check: the tests named for `PHONE-13` and `I18N-4`.
- Phone text is translated before it is cut to its width. Check: the tests named for `PHONE-13`.
- With the language `ru`, both phone versions show the note that `companion/encounters.go` writes when a contact and the player meet in person in Russian, in the conversation and in the contact list. They show it in upstream's short form: what happened, the place and the time, joined by ` · `. The words for what happened, `near` and the day are in Russian. The place has its Russian name, which goes into the long note before the note is shortened, and is then cut as upstream cuts it. People have their display names. The note is translated before it is cut into parts, and the stored note stays long and English. Check: the tests named for `PHONE-23`, `PHONE-24` and `PHONE-33`.
- The same holds for every other note the companion writes into a conversation. The summary of a meeting in person stays in the words the `meta` role wrote, after a Russian opening and with the Russian names of places. A message a person wrote is never translated as a note. Upstream cuts these notes at the first comma followed by a space, so one whose place has such a comma in its name loses its end, and its rest stays in English, apart from the Russian names of places. Check: the tests named for `PHONE-25`.
- With the language `ru`, the phone app shows a place's Russian name wherever a text, a note, a green action line, a contact's last line or a job's place holds the whole stored name. A Russian name that already stands there stays as it is, also where the stored name is part of it, as in `Склад Paper Boys`. With another language the app shows the stored name. Check: the tests named for `PHONE-33`.
- A name inside a longer place name that ViceNet knows is not taken for a place of its own, on the screen or in the note to the AI, even where the longer name has no Russian one. `Capri Concert Hall` keeps its `Capri`. Check: the tests named for `PHONE-33` and `PHONE-34`.
- Showing a place's Russian name changes no saved text, action, search or reply of `/api/v1`, and the lists of places the AI chooses from hold stored names. A text that the AI or the player writes in Russian is saved as written, with the Russian name where it has one. Speech, subtitles, narrator lines and the dashboard show places as they did without the list. Check: the tests named for `PHONE-33` and `PHONE-34` for saved texts and actions, and a read of the callers of `companion/fork_places.go` for the others.
- With the language `ru`, each green action line of the table "Green action lines" has the table's Russian from the reviewed dictionary, and is never sent to the AI translator. That holds also where the AI's own name for the place differs from the stored one, and the ` (place: ...)` that upstream then adds is not shown. Check: the tests named for `PHONE-33` and `PHONE-38`.
- With the language `ru`, a request for a text or for the suggestions ends with a note that gives the stored and the Russian name of each place the request names, where the two differ. The note asks for the Russian name in the message, in the case the sentence needs, and for the whole stored name in an `ACTION` line or a JSON field. A request that names no such place has no note, and neither has the request that writes a job. Check: the tests named for `PHONE-34`, which show what the model is asked and not what it answers.
- A place asked for by name is looked up by its whole stored name first, then, in any grammatical case, by its Russian name, and then as upstream does. Of several places with that name, the nearest is taken. Check: the tests named for `PHONE-35`.
- With the language `ru`, a contact's text names a place where it holds a whole stored or Russian name in any grammatical case, or a general word of `placeKinds` (`companion/fork_placekinds.go`) after a preposition. The first two words of a stored or Russian name of three words or more count too, where neither is one of the prepositions, articles and other common words in `ruStopWords` (`companion/fork_memory.go`) or `placeSmallRe` (`companion/fork_places.go`), a leading `the` apart. A name of one word, stored or Russian, counts only with a capital letter, and not where it is also a person's name in the mod's lists. Check: the tests named for `PHONE-36`.
- In a one-person conversation with the language `ru`, where the contact's last text names a place, the second suggestion is `Куда ехать?` where a meeting with that contact is planned and `Это где?` otherwise, and the third is `Дай метку на карте`. The first stays the AI's, and `meta` is still asked once per text. Where `meta` gives one suggestion, the two questions follow it, and where it gives none, neither shows. With another language and in a group, all three stay the AI's. Check: the tests named for `PHONE-36`.
- Upstream's rule that skips a contact's repeated action for 10 minutes does not hold for `GiveDirections` and `ShareLocation` where the player's text is the suggestion `Дай метку на карте`, word for word. For any other text it holds. Check: the tests named for `PHONE-37`.
- Where a contact answers that suggestion, does not refuse and sets no marker, the companion sets one: to the place the answer names, else to the place the contact's last text names, else to the planned meeting, else to the contact. An answer that refuses, in Russian or English, sets none. Check: the tests named for `PHONE-37`.
- A marker set to a place in answer to that suggestion ends the pin that follows a person, so the route stays on the place. A marker set to the contact ends a pin that follows anyone else. Check: the tests named for `PHONE-37`.
- Directions to a place the game does not know set no marker, and the green line says so with the place's name. After the suggestion `Дай метку на карте`, they count as an answer that set no marker. Where the companion then sets one, the green line has the form `GiveDirections: {1} (on your map)` for a place or a planned meeting, and a form of `Sent their location` for the contact. Check: the tests named for `PHONE-38` and `PHONE-37`.
- Each stored name in `companion/fork_places_ru.json` is one the companion loads, and no name in the file is empty, has a space at an end or is a person's name in the mod's lists. Check: the tests named for `PHONE-39`.
- Composed phone text is translated at display time, and stored relation levels, names and thread data stay as stored. Check: the tests named for `PHONE-14`.
- The native view colours `typing...` from the contact item's seventh field, in every language. Check: the tests named for `PHONE-15`, and a read of the Luau the plugin writes.
- A person the game protects, who gets no ViceNet ID, is a contact as others are after giving their number, and stays one after a restart. The phone does not list the character the player controls, or a person with no ViceNet ID beside a contact of the same name. Check: the tests named for `PHONE-18` and `PHONE-19`.
- The phone offers no meet-up, visit or ride with such a person, and the Game Master sends no texts from them. Check: the tests named for `PHONE-20`.
- While ViceNet's phone is open, in either version, the game phone's own controls are off. Check: in game, the game phone does not react while ViceNet's phone is open.
- Opening ViceNet's phone from the tile keeps a phone page that is already open and draws it on the game phone. Check: the tests named for `PHONE-16`.
- When the player puts the game phone away while `on_hud` runs, the log and the dashboard's status line say that the game phone is put away, and neither says that VISE lacks a feature. While the apps script reports neither the phone app nor `on_hud`, they say what `DASH-1` states, whether or not the phone is put away. Check: a read of the status strings, and the dashboard's status line after the phone is put away.

## The companion menu

These requirements cover the menu that upstream 2.2.25 opens beside the game's own `Greet` and `Taunt` while the player has a companion in focus: `companionmenu.go` and `handover.go` in `companion/`, and `plugin/src/companionmenu.h`. They belong to issue #198. The first word is the one option the game shows before the menu opens, `Companion` in English. A page is what the menu shows after a pick. A gun page is the page `Give Weapon` or `Take Weapon`, which lists guns. A label is the text of one option, and a pick is the label the player chose. The menu has no button of its own: it uses the game's focus on LT and the game's own buttons, on a controller too.

| Message | Direction | Format | Sent |
| --- | --- | --- | --- |
| `PMENU` | companion to plugin | `PMENU\t<id,id,...>\|<word>`, the first word in the chosen language after the ids. A `PMENU` with the ids alone is valid | as upstream sends it, and when the word changes |
| `PMPAGE` | companion to plugin | `PMPAGE\t<id>\t<page>\t<a\|b\|...>`, the page's name in English and its labels in the chosen language. An empty label leaves its button out | as upstream sends it |
| `pmenu` | plugin to companion | the fields `id`, `page`, `pick` and `fight`, the page's name in English and the pick as the player saw it. The page is empty where the first word was picked | on a pick |

## Scenarios

| ID | Example | Given | When (actor and command) | Then (outcome, or "none") |
| --- | --- | --- | --- | --- |
| MENU-1 | The one when each page goes out in Russian | the language `ru`, no AI provider, and a companion with whom every page can open, in turn with and without the player holding their hand | the companion sends the first page, `Anims`, `Hugs`, `Kisses`, `Greetings` and `Fun` | every label is the reviewed dictionary's Russian, and the page names are English. With the language `en`, every label is upstream's |
| MENU-2 | The one when a Russian label is picked | MENU-1 | the player picks each label of each page in turn | each pick does what its English label does: it opens the same page or sends the same commands |
| MENU-3 | The one when the labels are measured | the language `ru` | a test reads the first word and every label of MENU-1 and of a gun page | each has 1 to 39 bytes and no `\|`, and no two labels of one page are the same |
| MENU-4 | The one when a gun is picked from a list | the language `ru`, and a companion and a player with two guns each, two of them with the same name | the player opens `Give Weapon` and `Take Weapon`, picks a gun, and in a second case picks the Russian `Back` | the guns have the names upstream gives them, and only `Back` is in Russian. The picked gun changes hands. `Back` opens the first page |
| MENU-5 | The one when the first word is sent | a companion near the player, and the language `ru`, then `en` | the companion sends `PMENU` | the ids, a `\|` and the dictionary's Russian word, then the ids, a `\|` and `Companion`, the second without a change of the ids |
| MENU-6 | The one when the first word is picked | the language `ru` | the plugin reports a pick of the Russian word with an empty page | the first page is sent |
| MENU-7 | The one when the menu refuses | the language `ru`, no AI provider, a companion `Ray Reyes` with the name form `Рэй Рейес`, and a gun `Hawk & Little Morgan` | something the player picked fails for each reason that `menuWhy` tells apart, and for one it does not know | the notice is in Russian each time, with the gun's name as it is and `Рэй Рейес` for the companion |
| MENU-8 | The one when the plugin reads the first word | in turn, `PMENU` with two ids and a word, with the same ids alone, and with one id and a word | the player focuses on each of these people | each has the option, and nobody else has. It reads as the word sent, and as `Companion` where none was sent |

## Requirements

- Every label of the menu apart from gun names, and its first word, are in the chosen language from the reviewed dictionary, with no AI provider too. Check: the tests named for `MENU-1`, `MENU-4` and `MENU-5`, and in game with the language `ru` and LT held on a companion.
- A pick is turned back into its English label before anything compares it, so the menu does the same in every language. Check: the tests named for `MENU-2`, `MENU-4` and `MENU-6`.
- A label fits the plugin's 40-byte buffer with its closing zero, holds no `|`, and is the only one of its kind on its page. Check: the tests named for `MENU-3`.
- A refusal of the menu is in the chosen language, with the companion's display name. Check: the tests named for `MENU-7`.
- The plugin shows the first word it was sent, and finds the same people with and without one. Check: the tests named for `MENU-8`.
- The menu's pages and buttons with a controller are the game's own, and the fork adds no code for them. Check: in game with a controller, LT held on a companion shows the option, and its button opens the first page.

## English left in Russian

These requirements cover the dashboard (`companion/web/index.html` and fork JavaScript) and in-game text with the language `ru`. An excluded route is one of `#memory`, `#feed`, `#calls`, `#conversations`, `#bus`, `#events`, `#prompts`, `#log` and `#apidoc`. Page chrome is headings, table headers, buttons, labels, `.lead`, `.k`, `.note`, `summary`, placeholders, titles and tooltips. A data cell is any other text in `#main` of an excluded route. A template is a dictionary entry whose key holds the placeholders `{1}`, `{2}` and so on, each standing for one or more characters, and whose value holds the same placeholders. Each placeholder takes the fewest characters that let the rest of the template match, from left to right. Where several templates match, the one with the most literal characters wins. A job, its answers and a waiting offer are what "The phone with a controller" says. The job card is the block of lines the phone shows under the text that offers a job. The words of a step are what `objWords` in `companion/quest_manager.go` returns.

## Scenarios

| ID | Example | Given | When (actor and command) | Then (outcome, or "none") |
| --- | --- | --- | --- | --- |
| I18N-7 | The one when a HUD row holds a name | the language `ru`, and the template `To: {1} - # in earshot - Enter: say it...` | `hudText` gets `To: Mike - 3 in earshot - Enter: say it...` | the template's Russian with `Mike` and `3` in place |
| I18N-8 | The one when a captured part has its own entry | the language `ru`, the template `{1} - {2}` and an entry for `man, fighting` | `hudText` gets `Mike - man, fighting` | `Mike - ` followed by the entry's Russian |
| I18N-9 | The one when a notice holds a name | the language `ru`, and the template `{1} is dead` | `i18nGet` and `tr()` get `Mike is dead` and `Anna is dead` | the template's Russian with each name, and neither string is queued for the AI translator |
| I18N-10 | The one when a template is matched twice | the language `ru` | `hudText` gets the same string, the template is removed from the dictionary, and `hudText` gets the string again | the second result equals the first |
| I18N-11 | The one when choice answers are shown | the language `ru`, and a choice with the answers `Yes`, `No`, `Accept`, `Decline`, `Follow` and `Wait Here` | the companion sends the choice through `gameUIx`, and the MANAGE group through `showCtxGroup` | the answers and the heading are in Russian, and picking the first answer runs the first callback |
| I18N-12 | The one when a map blip has a label | the language `ru`, and a label a template matches | the companion sends `BLIP` and `UI blip` | each carries the template's Russian |
| I18N-13 | The one when a speech line equals a key | the language `ru`, and the speech line `Yes` marked by `hudRaw` in one HUD frame | the companion builds that frame, then the next frame without the line marked again | `Yes` shows as it is in the first frame, and the mark is gone in the next |
| I18N-14 | The one when built-in descriptions are read | none | the test collects the built-in descriptions of actions and triggers, the knowledge titles and categories, and the plugin names and descriptions | each has an entry in the dictionary |
| I18N-15 | The one when an excluded route is opened in Russian | a fresh data folder, no AI provider, and the language `ru` | a client sends `GET /api/i18n` | the reply holds a Russian value for `Open segments` from `#memory` |
| I18N-16 | The one when a dialog asks for confirmation | the language `ru` | the dashboard calls `confirm` or `prompt` with a fixed text that holds a number | the dialog shows the dictionary's Russian with the number in place |
| I18N-17 | The one when a line holds the separator twice | the language `ru`, and the template `{1} - {2}` | `hudText` gets `Mike - man - fighting` | `{1}` is `Mike` and `{2}` is `man - fighting` |
| I18N-18 | The one when a key or a text holds a number | the language `ru`, and a cache with an AI translation of `D-pad pick · Cross send · Square new replies · L#/R# scroll · Circle back` | the test reads the dictionary's keys, and `tr` and `hudText` get that hint with `L1/R1` | no key holds a digit outside a placeholder, and both give `Крестовина выбор · Крест отправить · Квадрат новые ответы · L1/R1 прокрутка · Круг назад` |
| I18N-19 | The one when a job card is shown in Russian | the language `ru`, no AI provider, both phone versions, and a job with a reason in its record, three steps, a reward, a place, a person with the name form of CYRNAME-1, and an offer that ends on Monday at 15:04. In turn, the job waits, is accepted, declined, expired, failed, completed, abandoned and cancelled | the phone shows the conversation | the labels `Mission:`, `Job:`, `Reward:`, `Location:` and `Expires:`, the state, each step and the word that joins the steps are in Russian. The time is `Пн 15:04`, and the person is `Рэй Рейес`. The title is as stored, the place has its Russian name of `PHONE-33`, and the reason is not on the card |
| I18N-20 | The one when every kind of step is shown | the language `ru`, no AI provider, and a job for each objective type a job can use, each step without its own description, with and without its optional parameters. In a second case, a job of twelve steps | the companion builds the job card | every step is in Russian, with only names of people, and of places with no Russian name, left in Latin letters, and `the spot`, `them`, `the crew` and a place such as `Ray Reyes's place` are in Russian too. The twelve steps are all in Russian |
| I18N-21 | The one when an AI provider could translate the card | I18N-19 and I18N-24 with a usable `meta` role, and a step whose description, `Knock on the blue door`, has no dictionary entry | the phone shows the card, and the map label is sent | no text of either is queued for the AI translator, and the description shows as it is |
| I18N-22 | The one when a job or a business visit shows a notice | the language `ru` and no AI provider | in turn, a job is offered, accepted, expires, fails for each reason the companion words itself, is abandoned and is completed, and a step that is not the last is completed. Then the player answers an offer that has expired, one already answered, one beyond the limit of jobs at once and one whose giver has no money left. Then a visit at a business ends with the player paying and with the player being paid, and `ChangeDestination` sets the waypoint | each notice's title and text, with its reason, and each refusal is in Russian, with the job's title, the sums, the name of the business and the waypoint's place as stored, and with the Russian name of a job's place. Accepting the job shows one notice, with the job's title. A completed step shows one notice, with the job's title, the Russian of `Next:` and the next step, or the Russian of `see the phone` where the companion knows no next step. No notice says that a goal was reached or changed |
| I18N-23 | The one when an answer goes out as the player's text | the language `ru`, then `en`, and a job offered with no text of its own | the player accepts the offer. In a second case, the player picks `Deny` | the giver's offer text, and the player's answer from `playerYesLines` or `playerNoLines`, are sent and stored in Russian, then in English as upstream words them |
| I18N-24 | The one when a job or a workplace has a map icon | the language `ru`, a job `Доставка` in progress with the step `Go to Ocean Beach`, a workplace with 3 employees, and in a second case a job whose Russian label is longer than 100 letters | the companion sends the icons' labels | each is the Russian of `Mission: {1} - {2}` and of `{1} (# working)` with the title whole, the step in Russian, the job's place under its Russian name and the workplace's name as it is. The long label is cut to at most 100 letters, `...` included, and is valid UTF-8 |
| I18N-25 | The one when the job forms are shown in Russian | the language `ru` and no AI provider | the text box shows its menu, and `Edit NPC Job` shows its fields | `Hire NPC`, `Edit NPC Job` and `Manager notes` with its help are in Russian |
| I18N-26 | The one when the AI and the API read a job | the language `ru`, and the job of I18N-19 in progress | the companion builds `questOfferNote` and the prompt of `questReaction`, saves the job, and answers `GET /api/v1/quests` | the words of the steps, the names and `expiresAt` are the English and stored forms upstream gives |
| I18N-27 | The one when a step's thing lies in the car | the language `ru`, and a job the model wrote with an `AcquireVehicle` step `Забери машину Эстер` and, right after it, `AcquireItem` steps for `сумка` and `аптечка` in its trunk, which `foldCarItems` joins to the first | the phone shows the job card, a notice names the step, and the map label is sent | each has the step as `Забери машину Эстер (внутри: сумка) (внутри: аптечка)`, cut only where I18N-24 cuts. The stored step keeps the form upstream gives it, `(сумка is in it)` |
| I18N-28 | The one when the contact list marks a job | the language `ru` and no AI provider, and a contact whose newest entry is a job offer | the game phone's contact list is sent | the mark `Mission` is in Russian |
| I18N-29 | The one when the new settings show in the game | the language `ru` and no AI provider | the settings menu shows `Companion menu`, and `Hire NPC` and `Edit NPC Job` show their fields | `Companion menu` and `Customer-facing?`, each with its description, are in Russian |

## Requirements

- `hudText` and `i18nGet` translate a string that has no whole-string entry through the template that matches it, and a whole-string entry wins over a template. Check: the tests named for `I18N-7` and `I18N-9`.
- Every number in a dictionary key is written as `#`, as the lookup writes it, so a reviewed entry is found and wins over the cache. Check: the tests named for `I18N-18`.
- A captured part is looked up again, and a part with no entry, such as a name, stays as it is. Check: the tests named for `I18N-7`, `I18N-8` and `I18N-17`.
- Template results are cached, so a string matched once is not matched again. Check: the tests named for `I18N-10`.
- `tr()` queues no AI call for a string a template matches. Check: the tests named for `I18N-9`.
- Choice answers and the MANAGE group's heading and choices are translated for display, and their callbacks still run by answer index. Check: the tests named for `I18N-11`.
- Map blip labels in `BLIP` and `UI blip` are translated through the templates. Check: the tests named for `I18N-12`.
- The map labels of `companion/placeblips.go` are translated before they are cut, and keep every letter. With the language `ru`, a job's place has its Russian name there, and a workplace keeps its stored one. Check: the tests named for `I18N-24`.
- The job card, its steps, its states, its answers and its clock are in the chosen language in both phone versions, and work with no AI provider. Each step is translated on its own where it is shown, and the steps are joined after that. People have their display names, places have their Russian names, and the Russian wording leaves a name in its base form. Check: the tests named for `I18N-19`, `I18N-20` and `PHONE-26`.
- The job card and the map labels never get a translation nobody has reviewed. Text with no dictionary entry shows as it is. Check: the tests named for `I18N-21`.
- The notices and refusals of jobs, and the notices of business visits and of `Heading to {1}. Waypoint set.`, are in the chosen language. A notice that names the step to do next has the job's title and `Next:` with that step. With the language `ru`, a job's place has its Russian name, and a business and the waypoint's place keep their stored ones. Check: the tests named for `I18N-22`.
- An offer text or an answer ViceNet words itself is in the chosen language before it is sent and stored. Check: the tests named for `I18N-23`.
- The entries of the text box's menu and the fields of its forms, and the entries of the settings menu, are in the chosen language. Check: the tests named for `I18N-25` and `I18N-29`.
- The English words that `foldCarItems` adds to a step of a job are translated where the step is shown. Check: the tests named for `I18N-27`.
- The mark on a contact whose newest entry is a job is in the chosen language. Check: the tests named for `I18N-28`.
- The words of a job's steps in AI prompts, stored jobs and API replies stay English. Check: the tests named for `I18N-26`.
- `hudRaw` keeps its speech marks for one HUD frame and clears them at the start of the next, however many lines it holds. Check: the tests named for `I18N-13`.
- The built-in descriptions of actions and triggers, knowledge titles and categories, and plugin names and descriptions have entries in the reviewed dictionary. Model, animation, asset and ped names are marked `noi18n` and reach no translator. Check: the tests named for `I18N-14`.
- On an excluded route, the dashboard's translation walker translates page chrome and leaves data cells untranslated. Check: the tests named for `I18N-15`, the probe's `ru-chrome` check, and the headless browser check of `#memory`.
- On `#memory` and `#npc`, a display path apart from the walker sends each memory text and bio to `POST /api/i18n/translate` and shows the translation from it or its cache, and the stored text stays English. A memory or bio the route does not translate, such as one over its 600-byte limit, shows in English. Check: the headless browser check of `#memory`, and a read of `memory.json` after the page is shown.
- The generated API reference text on `#apidoc` stays English. Check: the headless browser check of `#apidoc`.
- The dashboard shows `confirm` and `prompt` texts through the dictionary, with numbers matched as `#`. Check: the tests named for `I18N-16`, through the headless browser check.
- The dashboard's translation walker translates text over 600 characters through the dictionary only, and sends it to no translator. Check: the headless browser check, with a dictionary entry over 600 characters.
- The page title is translated, from the dictionary's entry for `ViceNet Dashboard`. Check: the headless browser check.

## The written Luau loads on VISE

These requirements cover the two scripts `plugin/src/vicenet.cpp` writes at every game start, `scripts\vicenet_ui.luau` and `scripts\vicenet_apps.luau`, and the probe check `luau-load`. A written script is the text the plugin writes, with its run-time values filled in. VISE's VM is a Luau VM built at the commit VISE 0.9.1 pins, `3d91c9d5c280c95bfc4be63aac46012cf861d394`, opened as VISE's `Script::install_api` opens it: the libraries `base`, `math`, `string`, `table`, `bit32` and `buffer`, no `utf8` and no `os` global, a `print` that raises an error, and stub `vise`, `WAIT` and `require` globals. A forbidden global is one of `utf8`, `os`, `io`, `debug`, `coroutine`, `loadfile`, `dofile` and `print`. A continuation byte is a byte from `80` to `BF`.

## Scenarios

| ID | Example | Given | When (actor and command) | Then (outcome, or "none") |
| --- | --- | --- | --- | --- |
| LUAU-1 | The one when a Russian line is recoded | VISE's VM running the top level of the written `vicenet_apps.luau` | a Luau test passes `Привет, Ёж ё` to `rmCode` | the bytes `C3 8F C3 B0 C3 A8 C3 A2 C3 A5 C3 B2 2C 20 C2 A8 C3 A6 20 C2 B8`, the bytes `utf8.char` gave |
| LUAU-2 | The one when a Cyrillic line is cut at its end | VISE's VM, the written `fit`, and a stub width that counts bytes | a Luau test passes `fit` a Cyrillic line, a mixed Latin and Cyrillic line, an empty line and a line of only continuation bytes, each with a width shorter than the line | each result is what `fit` gave with `utf8.offset(s, -1)` at `3e07390`, and a Cyrillic letter is never split |
| LUAU-3 | The one when a Cyrillic line is cut at its start | VISE's VM, the written `tail`, and a stub width that counts bytes | a Luau test passes `tail` a Cyrillic line, a mixed line, a one-letter line and a line that starts with a continuation byte, each with a width shorter than the line | each result is what `tail` gave with `pcall(utf8.offset, s, 2)` at `3e07390`, and the line that starts with a continuation byte comes back unchanged |
| LUAU-4 | The one when the scripts are loaded at `3e07390` | the probe's `luau-load` check | the A/B probe runs it on `main` at `3e07390` and on the candidate | it fails on the baseline naming `vicenet_apps.luau:214` and the error `attempt to index nil with 'char'`, and passes on the candidate |
| LUAU-5 | The one when a forbidden global hides in a function | a written script in which a function body, never run at load, calls `utf8.offset` | `luau-load` checks it | it fails naming the script, `utf8` and the line |
| LUAU-6 | The one when both scripts run their top level | the written `vicenet_ui.luau` and `vicenet_apps.luau` of the candidate | `luau-load` runs each top level in VISE's VM | both run to their end, and no forbidden global appears in either |

## Requirements

- The written Luau uses no `utf8` library. `RMAP` maps the two UTF-8 bytes of each code point from U+0410 to U+044F to the UTF-8 encoding of U+00C0 to U+00FF, built with `string.char`, `string.byte` and arithmetic, so its values are the two bytes `C3 80` to `C3 BF` and not one byte. Check: the tests named for `LUAU-1`.
- `fit` finds the first byte of the line's last character by skipping continuation bytes back from the line's end, and `tail` finds the second character's first byte by skipping continuation bytes forward from the second byte. Each gives the same string and index as the `utf8.offset` call it replaces on every input the script can pass it, and `tail` stops on a line that starts with a continuation byte, as the `pcall` made it stop. Check: the tests named for `LUAU-2` and `LUAU-3`.
- Nothing else in the written scripts changes for these requirements. Check: the diff of `plugin/src/vicenet.cpp`.
- `luau-load` loads each written script in VISE's VM, runs its top level, and fails naming the script, the line and the error where the top level raises one. Check: the tests named for `LUAU-4` and `LUAU-6`.
- `luau-load` also fails on any use of a forbidden global anywhere in a written script, inside functions included, naming the script, the global and the line. A local variable or a table field with a forbidden name is no use of the global. Check: the tests named for `LUAU-5`.
- `luau-load` takes the scripts from what the plugin writes at the commit under test, with no hand copy of their text. Check: a read of `probe/`, and the tests named for `LUAU-4`.
- The probe image builds Luau at VISE's pinned commit while the image builds, and the check downloads nothing of VISE. Check: a read of `probe/Dockerfile`, and the probe run with no network.
- `luau-load` runs the fork's Luau tests in the same VM. Check: the tests named for `LUAU-1`, `LUAU-2`, `LUAU-3` and `SUBNAME-4` run under `luau-load`.

## The speaker's name in bottom subtitles

These requirements cover bottom subtitles, which `render` in `companion/ui.go` builds and two drawers draw: the Luau HUD (`hudDraw` in the Luau `plugin/src/vicenet.cpp` writes) and ViceNet.exe's overlay (`companion/overlay_windows.go`). A speaker label is the speaker's name with its label, such as `Ray Reyes (to themselves)`, followed by `:`. A name run is an inline run in a `T` item: the byte `0x03`, eight hex digits `RRGGBBAA` of its colour, the speaker label, then the byte `0x04`.

| Speaker | Name run colour |
| --- | --- |
| a line that is only roleplay | `colRoleplay`, `F7B2D2FF` |
| a shouted line | `colShout`, `FF8A1EFF` |
| `You`, with no label | `F2C14EFF` |
| anyone else | `colAccent`, `5DE0C9FF` |

The first row that matches decides the colour.

## Scenarios

| ID | Example | Given | When (actor and command) | Then (outcome, or "none") |
| --- | --- | --- | --- | --- |
| SUBNAME-1 | The one when a Latin subtitle is built | the language `en`, `subtitle_mode` `bottom`, and `Dustin` saying `Hey there` | the companion builds the HUD frame | the first line is one centred `T` item, and its shadow pass, holding the name run `Dustin:` in `5DE0C9FF` followed by ` Hey there` |
| SUBNAME-2 | The one when the name's colour comes from the line | the lines of `You`, of a shouting NPC, and of an NPC whose line is only `*shrugs*` | the companion builds the HUD frame | the name runs are `F2C14EFF`, `FF8A1EFF` and `F7B2D2FF` |
| SUBNAME-3 | The one when ViceNet.exe's overlay lays out the runs | a stub measure that gives each character a fixed width, and the items of SUBNAME-1 and of a Russian line from `Рэй Рейес (про себя):` | the overlay's run layout places them | the line's first run starts at the name run's start plus the name run's measured width, in both |
| SUBNAME-4 | The one when the Luau HUD lays out the runs | a stub `vise.ui.measure_text` that gives each byte a fixed width, and the items of SUBNAME-3 | a Luau test run by `luau-load` passes them to `htext` | `draw_text` gets the line's first run at the name run's x plus the name run's measured width, in both |
| SUBNAME-5 | The one when the shadow pass is drawn | the shadow pass of SUBNAME-1, in colour `000000A8` | each drawer draws it | the name run is drawn in `000000A8`, as a roleplay run is in a dark pass |

## Requirements

- A bottom subtitle's first line is one `T` item that holds the name run and the line, centred as one text, so the line starts right after the name's real width as the drawer measures it. Check: the tests named for `SUBNAME-1`, `SUBNAME-3` and `SUBNAME-4`, and in game, no gap after the name.
- The name run's colour follows the colour table. Check: the tests named for `SUBNAME-2`.
- The companion builds the speaker label as "Names in Cyrillic" states and the line as the HUD shows it before this change, each on its own, and sends the joined item without translating it again. Check: the tests named for `SUBNAME-3` and `CYRNAME-3`.
- Each drawer measures the name run in the font it draws it with, after any recoding, and places the next run at the name run's end. Check: the tests named for `SUBNAME-3` and `SUBNAME-4`.
- The name run keeps the bold look names had: ViceNet.exe's overlay draws it twice, the second copy 0.0006 of the screen width to the right as `textB` did, and the Luau HUD draws it once, as it drew `textB`'s copies. Check: in game and in ViceNet.exe's overlay, the name looks as bold as before this change.
- In a pass whose colour is dark by the rule each drawer uses for roleplay runs, the name run takes the pass's colour. Check: the tests named for `SUBNAME-5`.
- `*roleplay*` runs in the line after the name run are drawn as before this change, and the name run's text is not parsed for `*`. Check: the tests named for `SUBNAME-2`.
- The overlay's run layout is code that builds on every platform, so its test runs in `go test ./...` on Linux. Check: the tests named for `SUBNAME-3`.
- Overhead lines, the phone and other `T` items hold no name run and are drawn as before this change. Check: a read of the diff of `companion/ui.go`.

## Names in Cyrillic

These requirements hold with the language `ru`. A person's name is the name ViceNet stores and shows for an NPC or for the player. A display name is the form of a name that ViceNet shows a Russian player. The name writer is the companion code that asks the AI `meta` role for a name's Cyrillic form. A name form is the Cyrillic form the name writer received and accepted.

## Scenarios

| ID | Example | Given | When (actor and command) | Then (outcome, or "none") |
| --- | --- | --- | --- | --- |
| CYRNAME-1 | The one when a name is first seen | the language `ru`, a stub `chat` for the `meta` role that returns `Рэй Рейес`, and the NPC `Ray Reyes` with no name form | the NPC speaks twice, the second time after the stub has answered | the first subtitle shows `Ray Reyes`, the second `Рэй Рейес`, `meta` is asked once with `Ray Reyes` in the prompt, and the cache `i18n\ru.json` holds the name form |
| CYRNAME-2 | The one when the name form is shown everywhere | CYRNAME-1 after the answer | the companion builds a bottom subtitle, an overhead line, the phone's contact row, the notice `Ray Reyes is dead` and the talk prompt | each shows `Рэй Рейес`, the talk prompt `TALK - РЭЙ РЕЙЕС` |
| CYRNAME-3 | The one when a label follows the name | CYRNAME-1 after the answer | `Ray Reyes` whispers, talks to themselves, and talks on the phone | the name runs are the dictionary's Russian of the templates `{1} (whispering)`, `{1} (to themselves)` and `{1} (on the phone)` with `Рэй Рейес` in place, each followed by `:` |
| CYRNAME-4 | The one when the original is kept | CYRNAME-2 | the companion saves the NPC, builds a prompt for any AI role but speech recognition that names the NPC, logs a line that names the NPC, and answers each API request the `#npcs` page and the NPC's page send | each holds `Ray Reyes` and no `Рэй Рейес` |
| CYRNAME-5 | The one when another language is chosen | the language `en`, or `de` | the NPC `Ray Reyes` speaks | the subtitle shows `Ray Reyes`, and `meta` is not asked for a name |
| CYRNAME-6 | The one when no AI can answer | the language `ru` and no usable `meta` role | the NPC `Ray Reyes` speaks | the subtitle shows `Ray Reyes`, and no AI call is made |
| CYRNAME-7 | The one when the answer is no name | the language `ru`, and in turn four stubs for `meta`, each always returning one answer: two lines, a line with no Cyrillic letter, 81 bytes, and a Cyrillic name holding the byte `0x04` | with each stub, `Ray Reyes` speaks 50 times over five minutes | with each stub, `meta` is asked three times, at least 60 seconds apart, no answer is cached, and the subtitle shows `Ray Reyes` |
| CYRNAME-8 | The one when a name equals a dictionary key | the language `ru`, the dictionary entry `Driver`, and an NPC named `Driver` whose name form is `Драйвер` | the companion shows the NPC's subtitle and a fixed string `Driver` | the subtitle's name is `Драйвер`, and the fixed string is the dictionary's value |
| CYRNAME-9 | The one when the companion starts again | CYRNAME-1 after the answer | the companion restarts and the NPC speaks | the subtitle shows `Рэй Рейес`, and `meta` is not asked again |
| CYRNAME-10 | The one when the dashboard shows names | the language `ru`, and CYRNAME-1 after the answer | a headless browser opens `#npcs`, then the NPC's page | the list shows `Рэй Рейес`, the NPC's page shows `Рэй Рейес` and `Ray Reyes`, the name form comes from the `dict` of `GET /api/i18n`, and every other API reply the pages read holds `Ray Reyes` |
| CYRNAME-11 | The one when a name is shown again before the answer | the language `ru`, a stub `meta` that answers after two seconds, and the NPC `Ray Reyes` with no name form | the NPC speaks three times within one second | `meta` is asked once |
| CYRNAME-12 | The one when no name form is needed | the language `ru`, the NPC `Михаил`, and the player's own lines labelled `You` | each speaks | no `meta` call is made, the NPC's subtitle shows `Михаил`, and `You` shows the dictionary's Russian |
| CYRNAME-13 | The one when the written name is cut at the token limit | the language `ru`, the `meta` role with the limit it ships with, then with 200, and a stub `meta` that first answers `Рэй Ре` with `finish_reason` `length`, then `Рэй Рейес` | `Ray Reyes` speaks, and speaks again 61 seconds later | the request's `max_tokens` is 1024, then 200, the first answer is not cached and the subtitle shows `Ray Reyes`, and the second answer is cached and shown |
| CYRNAME-14 | The one when a short name form is already in the cache | the language `ru`, and in turn: `Рэй` and `Рэй Ре` cached for `Ray Reyes` with a stub `meta` that answers `Рэй Рейес`, `Рэй Ре` with one that answers `Рэй`, `Рэй Ре` with one that answers `Рэй Рейе` with `finish_reason` `length`, `Ли` cached for `Leigh`, and nothing cached for `Leigh`, with one that answers `Ли`, and `Джо` for `Joe`, `Хью` for `Hugh` and `Шонесси` for `Shaughnessy` | the person speaks, speaks again after the answer, and speaks after a restart | `Рэй Рейес` is cached and shown in the first two, `Рэй Ре` in the next two and `Ли` for `Leigh`, each after one call in all, and `Joe`, `Hugh` and `Shaughnessy` keep their forms with no call |

## Requirements

- The name writer asks `meta` for a name's Cyrillic form the first time ViceNet shows that name to a Russian player, at most one call at a time per name, and never again once the cache holds the name form, apart from a form that may be cut and is not marked. Check: the tests named for `CYRNAME-1`, `CYRNAME-9` and `CYRNAME-11`.
- A cached name form may be cut where it has fewer words than the name, or where its last word has less than half the letters of the name's last word. The name writer asks for such a form unless the name is marked. An accepted answer that is not short in the same way replaces the form. A name whose cached form may still be cut after an answer, a first accepted answer included, is marked in the cache under a key of its own and never asked for again. A failed call marks nothing. The cached form is shown until it is replaced. Check: the tests named for `CYRNAME-14`.
- A name that holds a Cyrillic letter, and the label `You`, which the dictionary translates, get no call and no name form. Check: the tests named for `CYRNAME-12`.
- After a failed call, or a rejected answer where the cache holds no name form, the name writer asks for that name again no sooner than 60 seconds later, and at most three times in all per name while the companion runs. Check: the tests named for `CYRNAME-7`.
- The name writer's prompt gives the original name and asks for that name written in Cyrillic as Russian text writes it, and for nothing else. Check: the tests named for `CYRNAME-1`, and the prompt in the implementing part's report.
- The name writer accepts an answer only where it is one line, valid UTF-8, at most 80 bytes after trimming, holds a Cyrillic letter, holds no control character, and did not stop at the token limit. Any other answer is not cached. Check: the tests named for `CYRNAME-7` and `CYRNAME-13`.
- The name writer asks for at least 1024 tokens where the `meta` role has the limit it ships with. Any other `max_tokens` of 60 or more is kept. Check: the tests named for `CYRNAME-13`.
- The name form is kept in the cache `i18n\ru.json` under a key that no `tr()` key and no dashboard key can equal, and the cache keeps its format and the entries it holds, apart from a name form that may be cut. Check: the tests named for `CYRNAME-8`, `CYRNAME-9` and `CYRNAME-14`.
- Until the cache holds a name form, the name shows as it is. Check: the tests named for `CYRNAME-1` and `CYRNAME-6`.
- With a language other than `ru`, or with no usable `meta` role, names show as they are and no AI call is made for a name. Check: the tests named for `CYRNAME-5` and `CYRNAME-6`.
- A Russian player sees the display name in subtitles, overhead lines, the phone, notices, the talk prompt and the dashboard. The talk prompt applies `TEXT-8` to the display name. The game's own subtitles get no line, since `nativeSubtitle` in `companion/nativehud.go` always returns `false`, and are out of scope. Check: the tests named for `CYRNAME-2` and `CYRNAME-10`.
- The labels ` (whispering)`, ` (to themselves)` and ` (on the phone)` show through the dictionary's templates `{1} (whispering)`, `{1} (to themselves)` and `{1} (on the phone)`, with the display name in place of `{1}`. The ` (to <name>)` that `companion/convo.go` and `companion/dialogue.go` build reaches only AI prompts and stays as it is. Check: the tests named for `CYRNAME-3`.
- The name form is for display, for recognizing a name the player says or types (`TALK-1`) and for the name hints of speech recognition (`SPCH-9`). Stored names, the names in other AI prompts, saves, `ViceNet.log` and every API reply that carries a name keep the original. The one exception is the `dict` of `GET /api/i18n`, which serves the cache and so the name forms the dashboard shows. Check: the tests named for `CYRNAME-4` and `CYRNAME-10`.
- A person's page on the dashboard shows the display name and the original name. Check: the tests named for `CYRNAME-10`, through the headless browser check.

## Game-line placeholders and why a game line is not written down

These requirements cover the placeholder `onVanillaSpeech` in `companion/convo.go` shows while `overhead_vanilla` is on, and the log line `game line not written down` in `companion/vanilla.go`. A placeholder text is a description `speechContexts` holds after `speechByHash` has merged `viConvLabels` into it: 485 keys with 484 distinct descriptions. A placeholder is `(` followed by a placeholder text and `)`.

| Way a game line ends up not written down | Reason in the log line |
| --- | --- |
| speech-to-text for game lines is off when the line starts or ends | `speech-to-text off` |
| the same speaker starts a new line before this one is written down | `replaced by a newer line` |
| 20 seconds after the line started, it is still being captured, with its entry still in `harvActive` | `no end within 20 s` |
| 20 seconds after the line started, it has no entry in `harvActive` and no text has been written | `not written within 20 s` |
| the line is shorter than 400 ms | `too short (<seconds> s)` |
| the line is longer than 15 s | `too long (<seconds> s)` |
| an AI voice played within the line's length plus one second | `an AI voice was playing` |
| the speaker is not near enough to be heard | `too far` |
| with a provider other than `whisper_local`, all three speech-to-text slots were taken in the last 12 seconds | `three lines already being written down` |
| with `whisper_local`, another game line is being transcribed | `another line already being written down` |
| with `whisper_local`, a push-to-talk clip waits or is being transcribed | `your own words come first` |
| no audio was captured for the clip | `no audio captured` |
| the clip's level is below 300 | `too quiet (level <level>)` |
| speech-to-text returned an error | `speech-to-text error: <error>` |
| the text was taken as noise: under 2 or over 240 characters, a known junk phrase such as `thanks for watching` or `Продолжение следует...`, or music that `cleanVanillaText` rejects | `taken as noise` |

Where the length, AI voice, distance or slot check fails, the reason is the first failing one of those in the table's order, whatever happens to the clip after it for a voice sample.

## Scenarios

| ID | Example | Given | When (actor and command) | Then (outcome, or "none") |
| --- | --- | --- | --- | --- |
| VANILLA-1 | The one when every placeholder text is read | none | the test collects every placeholder text | each has an entry in the reviewed dictionary |
| VANILLA-2 | The one when a placeholder shows in Russian | the language `ru`, `overhead_vanilla` on, and an NPC who says a `GENERIC_HI` line | the companion builds the overhead line and, with `subtitle_mode` `bottom`, the bottom subtitle | each shows `(` followed by the dictionary's Russian of `says hi` and `)` |
| VANILLA-3 | The one when the real words arrive | VANILLA-2, and a stub recognizer that returns `Hey, how's it going?` | the line ends and is written down | the placeholder is replaced by `Hey, how's it going?`, shown as it is |
| VANILLA-4 | The one when a game line is dropped | each way in the table, set up with stubs | the companion handles the game line | `ViceNet.log` gets one `game line not written down` line that names the speaker, the line's kind and that way's reason |
| VANILLA-5 | The one when several checks fail | a game line 0.3 s long from a speaker too far away while an AI voice plays, and a 5 s line from a speaker too far away, wanted as a voice sample, whose clip is quiet | `harvestEnd` handles each | the reasons are `too short (0.3 s)` and `too far` |

## Requirements

- Every placeholder text has an entry in the reviewed dictionary. Check: the tests named for `VANILLA-1`.
- With the language `ru`, a placeholder shows its placeholder text's Russian inside the parentheses, over the speaker and at the bottom, and the real words that replace it are shown as they are. Check: the tests named for `VANILLA-2` and `VANILLA-3`.
- The log line `game line not written down` keeps its speaker and kind and adds the reason from the table for every way a game line ends up not written down. Check: the tests named for `VANILLA-4` and `VANILLA-5`.
- How game lines are captured, `overhead_vanilla`, `subtitle_mode` and their defaults stay as they are. How game lines are transcribed and dropped changes only as "Speech in and out" states. Check: a read of the diffs of `companion/vanilla.go`, `companion/voices.go` and `companion/convo.go`.

## The game plugin's fixes

These requirements cover `plugin/src/vicenet.cpp`, `plugin/src/backgun.h`, the Luau the plugin writes, the phone-screen library in `plugin/scripts/`, and `tools/fork_phone_letters.py`, which makes that library's letter picture. `PLUG-18` and `PLUG-19` belong to part X, `PLUG-28` to part PS, `PLUG-29` and `PLUG-30` to the sync to upstream 2.2.10, `PLUG-31` and `PLUG-32` to the fix of issue #193, the others to part B. `PLUG-1`, `PLUG-2`, `PLUG-18` and `PLUG-19` belong to issue #60, `PLUG-28` to issue #135, `PLUG-29` and `PLUG-30` to issue #165, `PLUG-31` and `PLUG-32` to issue #193, the others to issue #71. The plugin runs only inside the game, so a test named for a `PLUG` scenario runs the written Luau or the library with stubs, or compiles the function's source with stubs, and the requirement names what is looked at in the game. "As before" in this section and in the nine after it means as at `0465f1a`. An outfit collection is the game's object that holds the clothes of one outfit change.

## Scenarios

| ID | Example | Given | When (actor and command) | Then (outcome, or "none") |
| --- | --- | --- | --- | --- |
| PLUG-1 | The one when VISE never calls `on_hud` | the game phone is up, the phone-screen library is loaded (`SCREEN` is not nil), there is no view or it is the tile's, no page opened without the tile has arrived since the game phone came up or the tile was last tapped, and `on_hud` has never run | the Luau calls `phoneOk` | `true`, and tapping ViceNet's tile draws the phone's page on the game phone's screen |
| PLUG-2 | The one when the phone cannot be drawn | in turn: the game phone is put away, the phone is up with `on_hud` silent and `SCREEN` nil, the phone is up with `on_hud` silent, `SCREEN` not nil and a view that is not the tile's, and the same after that view, which arrived with the phone up, is gone, with the phone still up and the tile not tapped | the Luau calls `phoneOk` | `false` each time |
| PLUG-3 | The one when a companion is told to calm down | a companion in a fight, and a person who is no companion in a fight | the companion program sends `ACT calm_down` for each | the companion loses their foe and joins no fight for the seconds the command names, and the other person is calmed as before |
| PLUG-4 | The one when a removed person is still in use | a person who is held by each entity field the plugin keeps between ticks, such as the talk prompt, a companion's foe, the paired animation, an outfit job and the driver handles | the plugin deletes that person and calls `purgeEnt` | no field holds the person's handle, and no later tick passes it to a game function |
| PLUG-5 | The one when the keyboard layout is switched while typing | the text box is open with an English layout, Russian is the next layout, and Ctrl + Shift is the hotkey Windows uses | the player presses and releases Ctrl + Shift, or Win + Space, and then presses a letter key | the game window gets one layout-change request, and the text box gets the Russian letter and no space |
| PLUG-6 | The one when a key is held as the text box opens | the player walks with W held | the text box opens and the player lets W go | the game gets the key-up of W, and gets no key pressed after the box opened apart from the Windows key and those `PLUG-27` names. The same holds for Shift, Ctrl, Alt and Space, and none of them stays pressed when the box closes while it is held |
| PLUG-7 | The one when Caps Lock changes in another window | the game loses focus with Shift held | the player lets Shift go and presses Caps Lock in another window, returns and types in the text box | the letters have the case of the current Caps Lock state, and Shift, Ctrl and Alt count as up |
| PLUG-8 | The one when a person leaves during their outfit change | an outfit job whose game task is running | the person stops existing | the companion program gets the failure reply, and the plugin does not release the outfit collection the task uses |
| PLUG-9 | The one when companions board after one was dismissed | three companions in slots 0, 1 and 2, of whom slot 0 was dismissed | the other two board one car | their boarding ranks are 0 and 1 |
| PLUG-10 | The one when a wanted player has a companion from the street | a companion whose relationship group is shared with passers-by, and one whose group is the player's or the partner's | the player gets a wanted level | the relation between the shared group and the police is unchanged, and the other group becomes hostile to the police as before |
| PLUG-11 | The one when a companion is dismissed | a companion who is no bodyguard, and one who is | the plugin calls `releaseComp` for each | for both, the always-fight and never-flee settings and the block on reacting to events are off |
| PLUG-12 | The one when a game function faults late in a session | every game function the plugin checks with `nativeOk` has been checked once | the companion program sends `NATOFF` for the last one checked | `nativeOk` answers `false` for it |
| PLUG-13 | The one when the plugin shows its own words in Russian | the language `ru` | the plugin names the map icons of a waiting companion, a following companion and a visitor on the way, and writes each of its own notices to `vise.log`, apart from `No free seat in there` in `stopJackOfOurs` | the words in brackets and the notices are Russian, and with the language `en` they are as before |
| PLUG-14 | The one when a Cyrillic name is longer than its map-icon buffer | a companion and a visitor, each with a Cyrillic name longer than the plugin's buffer | the plugin names their map icons | each label is valid UTF-8 that holds a whole-letter prefix of the name and the whole word in brackets |
| PLUG-15 | The one when an animation set is no longer needed | two people who play animations from the same set, one ending before the other | each task ends, or its person stops existing | the set is still loaded after the first end and is released once after the second |
| PLUG-16 | The one when a car does not spawn | a spawn job that loaded its car model | in turn: the game refuses the car, the spawn queue stays busy until the job's time is up, and the car does not appear at the point | the model is released once in each case, unless another open job uses it |
| PLUG-17 | The one when a spawned person has settled | nine people or cars spawned within eight seconds | each one's settling time ends, or it stops existing | the collision-loading flag of each one that exists is switched off once, after its own settling time |
| PLUG-18 | The one when the phone's own screen shows Russian | the page is drawn on the game phone's screen, and VISE's letter atlas has no Cyrillic | a page holds Russian letters, `«`, `»`, `„`, `№`, `−` or `●`, alone or mixed with Latin text | each of these characters is one piece of ViceNet's letter picture, in its place in the line and with capitals as tall as the Latin ones, VISE's `ui_kit_draw.text` gets none of them, and no frame of a full Russian Messages page draws more than 335 script sprites, the library's own budget, where each message is a part of at most 160 letters, as the companion sends it to this screen. A contact's circle holds the first letter of its Russian name |
| PLUG-19 | The one when the letter picture does not load | VISE refuses ViceNet's letter picture | pages with Russian text are drawn on the game phone's screen | the Russian text is in Latin letters, and `vise.log` gets the line `ViceNet phone: no Cyrillic letters: <reason>` once |
| PLUG-25 | The one when the player types a capital letter and a space | the text box is open | the player presses and holds Shift, Ctrl, Alt or Space, alone or with a letter, or Win + Space | the game gets none of the four keys, the text box still gets the capital letter, the space typed without the Windows key and the Ctrl of a shortcut, and after the Windows key with any of these keys the Start menu stays closed. With the box closed, the game gets all of them |
| PLUG-26 | The one when Windows uses another layout hotkey | in turn, Windows' hotkey between languages is left Alt + Shift, Ctrl + Shift, none, and not set in the registry | the player presses Alt + Shift, Ctrl + Shift and Win + Space in the text box | only the chosen hotkey and Win + Space send a request, one for each press. Not set counts as left Alt + Shift. A key pressed after the two hotkey keys and before the first of them is released cancels the request |
| PLUG-27 | The one when the player leaves the text box with Alt + Tab | the text box is open | the player presses Alt, without Ctrl, with Tab, Esc or F1 to F12 | Windows and the game get Alt and that key, and both key-ups. With any other key, neither is passed on |
| PLUG-28 | The one when a suggestion is picked on the phone's own screen | the letter picture loads, then VISE refuses it | a conversation with the items `s`, `S` and `s` is drawn on the game phone's screen | the row of the `S` item starts with `● `, or with `- ` in the second case, the other rows have no mark, and the item's own text is unchanged |
| PLUG-29 | The one when the plugin is unloaded with long guns on backs on | `keepHook` has put the address of `neededOurs` into the game's table entry | VISE calls `vise_plugin_shutdown` | the plugin's tick is unregistered first, and then the entry holds the game's own address again |
| PLUG-30 | The one when the table entry is not ViceNet's at the unload | in turn: the entry holds an address that is neither ViceNet's nor the game's, `keepHook` never wrote the entry, and the table cannot be read | VISE calls `vise_plugin_shutdown` | nothing is written, and the shutdown runs to its end |
| PLUG-31 | The one when a cut falls on an accented letter | a page title, a contact's name or a contact's last text longer than its row, with `ã`, `é`, `ç`, `Á`, `ñ` or `ü` at any place where the cut can fall | the page is drawn on the game phone's screen | the page is drawn within VISE's 120000 steps for one callback, and the text ends with `...` inside its row |
| PLUG-32 | The one when contacts have long Russian last texts | contacts with Russian names and unread texts: three with last texts of 125, 271 and 122 letters above the three fixed rows, or six with last texts of 271 letters each | the page is laid out and painted for the first time, in one tick | that tick stays within VISE's 120000 steps for one callback |

## Requirements

- ViceNet's phone counts as drawable when the game phone is up, drawing has not failed, and one of two holds. `on_hud` ran in the last 3 seconds, whatever the view. Or the phone-screen library is loaded (`SCREEN` is not nil), the view, if there is one, is the tile's, and no page opened without the tile has arrived since the game phone came up or the tile was last tapped. Check: the tests named for `PLUG-1` and `PLUG-2`, and in game with VISE's frame generation on, whether tapping ViceNet's tile opens its phone.
- `ACT calm_down` for a companion ends their fight and starts their break. For anyone else it works as before. Check: the tests named for `PLUG-3`, and in game, whether a companion stays out of the fight after Calm Down.
- `purgeEnt` clears every field that can hold a deleted person's handle. Check: the tests named for `PLUG-4`.
- While the text box captures the keyboard, the game and Windows get only the Windows key, Alt without Ctrl with Tab, Esc or F1 to F12, and the key-up of each key they saw go down. Check: the tests named for `PLUG-6`, `PLUG-25` and `PLUG-27`, and in game, whether the character stands still while the player types a capital letter and a space, and whether the Start menu stays closed after Win + Space.
- In the text box, the layout hotkey between languages set in `HKCU\Keyboard Layout\Toggle`, value `Language Hotkey` or, without it, `Hotkey`, and Win + Space each post one `WM_INPUTLANGCHANGEREQUEST` for the next installed layout to the game window. The hotkey counts when either of its two keys is let go. Check: the tests named for `PLUG-5` and `PLUG-26`, and in game, whether the layout switches in the text box.
- The Caps Lock state and the modifier keys are read again when the game window comes back to the front. Check: the tests named for `PLUG-7`.
- An outfit collection is not released while a game task may use it. Check: the tests named for `PLUG-8`.
- A companion's boarding rank counts from their own slot. Check: the tests named for `PLUG-9`.
- A wanted level changes the relation to the police only of a relationship group that belongs to the player or the partner. Check: the tests named for `PLUG-10`, and in game, whether passers-by stay calm when the player is wanted.
- A dismissed companion gets back a passer-by's reactions, a bodyguard or not. Check: the tests named for `PLUG-11`.
- The table of checked game functions has room for every function the plugin checks. Check: the tests named for `PLUG-12`.
- The plugin's own map-icon words and notices follow the chosen language. The notices appear only in `vise.log`. The one exception is `No free seat in there` in `stopJackOfOurs`, which stays English. Check: the tests named for `PLUG-13`, and in game with the language `ru`, the map icon of a waiting companion.
- A map-icon label never splits a UTF-8 sequence and never loses its word in brackets. Check: the tests named for `PLUG-14`.
- Each animation set, car model of a failed spawn and collision-loading flag is released once, after the last task that uses it has ended, and never while another person or job still uses it. Check: the tests named for `PLUG-15`, `PLUG-16` and `PLUG-17`, and in game, an hour with companions, animations and spawned cars without a crash.
- Where the letter picture loads, the characters it holds are, on the game phone's screen, measured and drawn from it, and all other text by VISE's `ui_kit_draw`. The width of a line is the sum of both, so alignment and line breaks hold. Check: the tests named for `PLUG-18`, and in game with VISE's frame generation on, whether a Russian contact name and message are readable and as large as Latin text.
- Where the letter picture does not load, the page is laid out from text already written in Latin letters. Check: the tests named for `PLUG-19`.
- On the game phone's screen, the picked suggestion has a mark before its text. The mark is only drawn and is no part of the text that is sent. Check: the tests named for `PLUG-28` and `PHONE-6`, and in game, whether the mark follows the D-pad.
- On the game phone's screen, a page title, a contact's name and a contact's last text are shortened to their row, and one tick that lays out and paints a page of contacts stays within VISE's 120000 steps for one callback. Check: the tests named for `PLUG-31` and `PLUG-32`, and in game, whether the app opens from its tile with long Russian last texts and one that has `ã`, with no `Luau execution budget exceeded` in `vise.log`.
- After an unload, the game's table holds no address inside the plugin that the plugin put there, and an address someone else put there stays. Check: the tests named for `PLUG-29` and `PLUG-30`, and in game, leaving the game with a rifle on a companion's back.
- `tools/fork_phone_letters.py` makes the letter picture and its table from Roboto, and `--check` fails where the picture's pixels or the table differ from what it makes. Check: `python3 tools/fork_phone_letters.py --check` passes on the committed files and fails after a number in the table is changed.

## Companions put their guns away

These requirements cover `drawWithMeTick` and the companions' `calm_down` command in `plugin/src/vicenet.cpp`, and the calm-down order in `companion/fork_orders.go`. They belong to issue #113. The player's gun is away when the player holds no gun, and holsters means that the game is told to put the unarmed hands in place of the weapon. The rules on the player's own gun hold while companions draw with the player, which is the default.

## Scenarios

| ID | Example | Given | When (actor and command) | Then (outcome, or "none") |
| --- | --- | --- | --- | --- |
| GUN-1 | The one when the fight outlasts the player's gun | the player drew, a companion on foot drew too and is in a fight, and the player puts the gun away | the fight ends | the companion holsters exactly once, and not before the end of the fight |
| GUN-2 | The one when the companion fought alone | the player never drew, and a companion on foot is in a fight | the fight ends | the companion holsters exactly once |
| GUN-3 | The one when the player draws again | a companion in a fight, and the player's gun put away and then drawn again | the fight ends | the companion does not holster, until the player puts the gun away again |
| GUN-4 | The one when a companion is told to put the gun away | an armed companion on foot, aiming at somebody or not, with the player's gun drawn or away | the companion program sends `ACT calm_down` for them | the companion holsters at once and stops aiming, and draws again when the player next draws |
| GUN-5 | The one when somebody else is calmed | an armed person who is no companion | the companion program sends `ACT calm_down` for them | they are calmed as before and do not holster |
| GUN-6 | The one when the companion cannot holster now | in turn: a companion in a vehicle, one who aims at somebody after a fight, a dead one, and one who was dismissed | the player's gun is away and the fight is over | the first holsters after getting out and the second after the aim ends, and the last two are left alone |
| GUN-7 | The one when the order names the gun | none | the player says, in turn, `Убери свой ствол`, `убери свою пушку`, `спрячь пушку`, `Убери дробовик`, `опусти автомат`, `Спрячь свою винтовку`, `Put your gun away`, `Kyle, put that gun away` and `holster your weapon`, then `Где твоя пушка?`, `Убери машину`, `Не убирай пушку`, `Не убирай дробовик`, `put your gun on the table`, `I put my gun away` and `don't put your gun away` | each of the first nine is a calm-down order, and none of the others is |
| GUN-8 | The one when nobody fought | the player's gun drawn, and in turn: a companion on foot, a companion in a vehicle, and nobody who follows | the player puts the gun away | the first holsters exactly once, the second exactly once after getting out, and a person who joins the player afterwards does not holster |

## Requirements

- A companion on foot holsters after a fight once the player's gun is away. Check: the tests named for `GUN-1`, `GUN-2`, `GUN-3`, `GUN-6` and `GUN-8`, and in game, whether a companion's gun is gone a moment after the last opponent is down.
- Every calm-down order makes a companion on foot holster at once, whether or not its words name a gun. A companion in a vehicle holsters after getting out, if the player's gun is away then and companions draw with the player. For anyone else the order works as before. Check: the tests named for `GUN-4`, `GUN-5` and `GUN-6`, and in game with `Убери пушку`.
- An order to put a gun away counts with `свой`, `свою`, `свои`, `своё`, `этот`, `эту`, `это`, `your` or `that` before the gun, the English forms at the start of a clause. A line that forbids it, or that tells about the speaker's own gun, does not. Check: the tests named for `GUN-7`.

## Guns in orders and aims

These requirements cover `fork_gunorders.go` in `companion/`, the `DropYourGun` action and the player's aim in `events.go`. They belong to issues #117 and #119. The attack order is the player's last line, for 45 seconds, where it tells somebody to attack. An aim begins when the player's gun first points at a person, and goes on over every gap of less than 1 second, also one in which the gun points at somebody else.

A `DropYourGun` action file that the user edited keeps its own rules.

## Scenarios

| ID | Example | Given | When (actor and command) | Then (outcome, or "none") |
| --- | --- | --- | --- | --- |
| GUN-9 | The one when a companion is told to shoot | a companion with a gun in their hands | the player says `Маек, стреляй в него!`, `Shoot him!` and `Shoot him, put it in his head!`, then `Брось пушку`, `Drop your gun or I'll shoot`, `Drop it or I'll shoot`, `Put down your weapons or I'll shoot you` and `Nice weather` | the companion is not offered `DropYourGun` after the first three lines, and is after the others |
| GUN-10 | The one when the player aims at somebody else | a companion with a gun in their hands, and no attack order at the start | the player points a gun, in turn: at somebody else while another companion aims too, at somebody else while a stranger aims too, at the companion, at nobody. In one more case the player looks at somebody else without a gun. In the last one the player points a gun at somebody else and says `Drop your gun or I'll shoot` | the companion is not offered `DropYourGun` in the first and the last case, and is in the others |
| GUN-11 | The one when a stranger holds the gun | an armed person who is no companion | the player orders an attack and aims at somebody else | the person is offered `DropYourGun` |
| AIM-1 | The one when the aim slips | a person within 30 metres who said something a moment before, and one who did not | the player aims at the first for 2.5 seconds and at the second for 5, and the aim is off them for 0.25 seconds after every 0.9 seconds | one event that the player is pointing a gun at them, and one line from them |
| AIM-2 | The one when the aim holds | a person within 30 metres | the player aims at them for 2.5 seconds without a gap | one event and one line from them |
| AIM-3 | The one when a passer-by walks through the aim | two people | for 1.8 seconds the player aims at the first, and for 0.2 seconds after every 0.9 seconds at the second | one event for the first person, none for the second |
| AIM-4 | The one when the player looks away | a person | the player aims at them for 0.5 seconds, looks away for 1.2 seconds, and aims again for 0.5 seconds | no event |
| AIM-5 | The one when the program's own reaction asks for no line | the trigger `vicenet_aimed_at_reacts` ready to fire, and a person who reacted to a pointed gun within the last minute, or a request for another person's reaction to a pointed gun that still waits | the player aims at the person | the trigger's cooldown does not start before it fires |

## Requirements

- A companion is not offered `DropYourGun` while the player's attack order stands, unless the line also holds an English `drop` or `put down` right before `it`, or before `the`, `your` or `that` and `gun`, `weapon`, `pistol`, `rifle`, `shotgun` or `piece`, also in the plural. Whether the companion attacks stays their own choice. Check: the tests named for `GUN-9` and `GUN-11`, and in game with `Стреляй в него`.
- A companion is not offered `DropYourGun` while the only gun pointed, those of companions aside, is the player's own and points at somebody else. Check: the tests named for `GUN-10` and `GUN-11`.
- An aim at a person that has gone on for more than 1.2 seconds is recorded as a threat, at most once in 60 seconds per person. Check: the tests named for `AIM-1`, `AIM-3` and `AIM-4`, and in game with a person who walks away.
- One aim gets one line from the person aimed at. When the program's own reaction asks for that line, the cooldown of the trigger `vicenet_aimed_at_reacts`, 30 seconds by default and one for all people, starts without the trigger firing. The cooldown does not start where that person answered a pointed gun within the last minute, or where a request for a reaction to a pointed gun already waits and theirs would join it. Check: the tests named for `AIM-1`, `AIM-2` and `AIM-5`.

## Installing and starting local Whisper

These requirements cover `companion/whisper.go`, `package/install-whisper.ps1` and the fork file that sets the default model. They belong to part C, issue #61. The server is whisper.cpp's `whisper-server`. A build is one of its release zips, for the CPU or for an NVIDIA GPU. An English-only model is one whose file name ends in `.en.bin`.

## Scenarios

| ID | Example | Given | When (actor and command) | Then (outcome, or "none") |
| --- | --- | --- | --- | --- |
| WHIS-1 | The one when the player switches to the GPU build | the CPU build is installed and `whisper_gpu` is `false` | the player starts an install with the GPU chosen | the GPU build is downloaded and replaces the CPU build, and `whisper_gpu` is `true` once it is installed |
| WHIS-2 | The one when the switch fails | WHIS-1, and a download that fails | the player starts the install | the CPU build still works, `whisper_gpu` stays `false`, the dashboard shows the error, and a second try downloads again |
| WHIS-3 | The one when the server starts | an installed build and model | the companion starts the server | its arguments are those of the table of flags in this section |
| WHIS-4 | The one when a download is damaged | a stub server that sends a model, or a build zip, whose SHA-256 differs from the expected one | the companion and the install script each download it | the file is deleted, nothing is installed from it, and the error names the file |
| WHIS-5 | The one when a file has no expected SHA-256 | a model or a build zip with none known | the companion or the script is asked for it | it is not installed, and the error says why |
| WHIS-6 | The one when Russian is chosen and no model was | the default settings, which store `ggml-base.en.bin`, and in turn: no model installed, only `ggml-base.en.bin` installed by the installer, and both it and `ggml-base.bin` installed | the companion looks up the model in use and the model to install with the language `ru` | the model to install is `ggml-base.bin` each time, the model in use is `ggml-base.bin`, `ggml-base.en.bin` and `ggml-base.bin`, and the dashboard's note names an English-only model only while one is in use |
| WHIS-7 | The one when the default stays or the player chose a model | in turn: the default settings with the language `en`, and `whisper_model` set to `ggml-small.en.bin` with the language `ru` | the companion looks up the model in use and the model to install | `ggml-base.en.bin`, then `ggml-small.en.bin` |
| WHIS-8 | The one when the newest builds are on a prerelease tag | a release list whose newest entry with zips is a prerelease, holding `whisper-bin-x64.zip` and `whisper-bin-win-cuda-12.4.0-x64.zip` | the companion and the script each pick a build for the GPU, then for the CPU | the `cuda-12` zip, then `whisper-bin-x64.zip` |
| WHIS-9 | The one when a release has no CPU zip | a release that holds only zips named `cuda`, `cublas` or `arm` | the companion and the script each pick a CPU build | neither picks one of them |
| WHIS-10 | The one when a new server accepts a connection and does not answer | a stub server that never answers a request | the companion waits for the server to be ready | the wait ends within 40 seconds, and the state says that the server did not start |
| WHIS-11 | The one when the setup wizard installs Whisper over a GPU build | the GPU build is installed, `whisper\bin\build.url` holds the address of the zip an install chooses, and `whisper_model` is `ggml-large-v3-turbo-q5_0.bin` | the player presses `Install local Whisper` in the setup wizard without another choice, or starts an install that names no model | no build and no model that is already there is downloaded, the GPU build stays, and `whisper_model` and `whisper_gpu` keep their values |
| WHIS-12 | The one when the server of the GPU build stops at once | the GPU build, whose server ends right after its start with a message in `server.log` | an install ends and starts the server | the Whisper page's error holds that message and says that turning the GPU build off and installing again brings back the CPU build |
| WHIS-13 | The one when the player looks at the model list | in turn: a PC whose Windows folder holds `System32\nvcuda.dll`, which NVIDIA's driver installs, and a PC without it | the player opens the Whisper page, in English and in Russian | only `ggml-large-v3-turbo-q5_0.bin` is marked, as recommended with the GPU build, then only `ggml-small.bin` is marked, as recommended. Every entry is in the page's language, and the model in use and the model an install that names none takes are those of `WHIS-6` and `WHIS-7`. In each state of `WHIS-16`, the page selects the model and the build the wizard preselects, and it requests no install |
| WHIS-14 | The one when another build of the same kind is installed | a CPU build, in turn with no `whisper\bin\build.url`, with the address of another zip in it, and with the address of the zip an install chooses | the player starts an install of the CPU build with the companion, and with the script | the first two builds are replaced and `build.url` then holds the chosen zip's address, and the third is not downloaded again. Where the companion can download neither zip, the installed build stays and the install still succeeds |
| WHIS-15 | The one when the server stops later | a server that has run longer than 20 seconds and then ends with a message in `server.log` | it stops without ViceNet stopping it | the log and the Live Feed show that message, on the GPU build with the way back to the CPU build |
| WHIS-16 | The one when the setup wizard offers a model and a build | in turn, on the two PCs of `WHIS-13`: nothing installed and the default settings, which store `ggml-base.en.bin`. Then, on the PC with `nvcuda.dll`: nothing installed and in turn `ggml-small.en.bin` and `ggml-base.bin` stored, and the CPU build installed with `ggml-base.en.bin`. Then, on the PC without it: the GPU build installed with `ggml-large-v3-turbo-q5_0.bin` | the player opens the wizard's step `Voices` with the local Whisper, in English and in Russian, and presses `Install local Whisper` | the list is the marked one of the Whisper page, with each model's size, and the text beside it gives the size of the CPU and of the GPU build. The preselected model is `ggml-large-v3-turbo-q5_0.bin` with the box `NVIDIA GPU build (CUDA)` ticked, then `ggml-small.bin` with no such box, then `ggml-small.en.bin` and `ggml-base.bin`, each with the box ticked, then `ggml-base.en.bin` with the box clear, then `ggml-large-v3-turbo-q5_0.bin` with the box ticked. No install is requested before the press, and the press requests one of the model and the build that are shown |
| WHIS-17 | The one when the Dashboard page's to-do list offers local Whisper | in turn: speech recognition by `whisper_local` with nothing installed, and with a build and a model installed and the server stopped | the player reads the hint, and presses `Install Whisper`, then `Start Whisper`, on the Dashboard page | the hint names no size and points to the Whisper page, whose text gives the size of the CPU and of the GPU build, and whose list gives each model's. The first press opens that page and requests no install, and the second requests a start of the server and no install |

## Requirements

- Changing between the CPU and the GPU build installs the chosen build. `whisper_gpu` and the installed build change only after a download that succeeded. Check: the tests named for `WHIS-1` and `WHIS-2`.
- The server's flags come from the benchmark on the player's PC, whose measurement the part's decision record holds. They are those of the table below. Check: the tests named for `WHIS-3`.
- An install also downloads the speech detection file `ggml-silero-v6.2.0.bin`, checked like a model. An install where only that download fails still succeeds, and the server then starts without the speech detection flags. Check: the tests named for `WHIS-3`.
- Once a server of the GPU build is ready, ViceNet sends it one request with a silent clip and speech detection off, so that the graphics card's first use happens before the player speaks. Check: the tests named for `WHIS-3`.
- Every model and build has an expected SHA-256, from ViceNet itself or from the release's own published digest, and a file that does not match is never installed. Check: the tests named for `WHIS-4` and `WHIS-5`.
- With a language other than English, the default model is `ggml-base.bin`. A stored `ggml-base.en.bin` is the default and no choice of the player, and it stays in use only until `ggml-base.bin` is installed. Any other stored model is the player's choice and is kept. Check: the tests named for `WHIS-6` and `WHIS-7`.
- The companion and the script see prerelease tags, recognize a GPU build by `cuda` or `cublas` in its name, and never take one as the CPU build. Check: the tests named for `WHIS-8` and `WHIS-9`.
- Each request that asks a new server whether it is ready has a timeout. Check: the tests named for `WHIS-10`.
- An install that names no model keeps the installed kind of build and the player's model. Where neither is there, it installs the CPU build and the default model. Check: the tests named for `WHIS-11`.
- The setup wizard shows the Whisper page's model list and the size of each model and build, and offers the GPU build where NVIDIA's driver or a GPU build is installed. It preselects the installed kind of build and the model in use. Where no build is installed, it preselects the GPU build if NVIDIA's driver is there, and the marked model unless a model other than `ggml-base.en.bin` is stored. Only its button starts an install, where `ggml-base.en.bin` stands for the default model as in `WHIS-6`. Check: the tests named for `WHIS-11` and `WHIS-16`.
- A server that stops within 20 seconds leaves its last log lines in the Whisper page's error. Check: the tests named for `WHIS-12`.
- The Whisper page marks one model: `ggml-large-v3-turbo-q5_0.bin` where NVIDIA's driver is installed, as recommended with the GPU build, and `ggml-small.bin` elsewhere, as recommended. The mark changes no setting. The page selects the model and the build by the wizard's rule. Until a build is installed, the page and the wizard keep the choice an install was last started with. Check: the tests named for `WHIS-13`.
- `Install Whisper` on the Dashboard page opens the Whisper page, where the player chooses the model and the build, and starts no install. The hint beside it points to that page for the download sizes. Check: the tests named for `WHIS-17`.
- An install puts the address of the build's zip into `whisper\bin\build.url`, as part of the build. Check: the tests named for `WHIS-14`.
- The companion and the script replace a build whose `build.url` is missing or names another zip than the one they choose. That zip is the pinned `b5907` one where the release list can't be read, and the companion also takes the pinned one where the chosen zip can't be downloaded and the installed build is not the pinned one. Check: the tests named for `WHIS-14`.
- Where the companion can't replace a build of the chosen kind, that build stays, the Live Feed says why, and the install goes on. Check: the tests named for `WHIS-14`.
- A server that stops by itself after more than 20 seconds leaves its last log lines in the log and in the Live Feed, on the GPU build with the way back to the CPU build. ViceNet does not change the build. Check: the tests named for `WHIS-15`.

The flags of `whisper-server` for `WHIS-3`:

| Flag | Value | When |
| --- | --- | --- |
| `-m` | the model in use | always |
| `--host`, `--port` | `127.0.0.1` and `whisper_port`, `8178` where it is 0 | always |
| `--inference-path` | `/v1/audio/transcriptions` | always |
| `-t` | half of the logical processors, at least 2 and at most 8 | always |
| `-l` | `auto`, which applies to a request that names no language | always |
| `--vad`, `-vm` | on, with the path of `ggml-silero-v6.2.0.bin` | the file is in `whisper\models` |
| `-vp` | `400` | with `--vad` |

ViceNet passes no other flag, so beam size, best-of, non-speech token suppression and flash attention keep the server's defaults.

## Speech in and out

These requirements cover speech recognition (`stt.go`, `vanilla.go`, `fork_dictate.go`) and voices (`voices.go`, `voicedesign.go`, `speech.go`, `voicesample.go`, `tts.go`, `sapi_windows.go`, `fork_i18n.go`), all in `companion/`. They belong to part D, issue #62. `SPCH-16` also covers `ui.go`, and `SPCH-17` covers `audio116.go`. `SPCH-16` and `SPCH-17` belong to issue #83. A game line is a line the game's own voices speak, and those voices speak English. A junk phrase is one Whisper writes for noise or silence. A Windows voice is one of the voices installed in Windows, each with its own language.

## Scenarios

| ID | Example | Given | When (actor and command) | Then (outcome, or "none") |
| --- | --- | --- | --- | --- |
| SPCH-1 | The one when a game line is recognized in a Russian game | the language `ru` and a stub recognizer | a game line, a game voice sample and a push-to-talk clip are each transcribed | the requests carry the language `en`, `en` and `ru` |
| SPCH-2 | The one when Whisper writes a Russian junk phrase | a recognizer that returns, in turn, `Продолжение следует...`, `Субтитры сделал DimaTorzok`, `КОНЕЦ` and `ПОЕТ` | each comes back for push-to-talk, for a game line and for dictation | nobody is spoken to, the game line is dropped with the reason `taken as noise`, and the dictated field is unchanged |
| SPCH-3 | The one when real speech resembles a junk phrase | a recognizer that returns, in turn, `Продолжение следует, я так думаю`, `Это конец`, `Thank you.` and `Bye` | each comes back for push-to-talk and for dictation | each text is used |
| SPCH-4 | The one when a fallback voice reads Russian | the language `ru`, an installed Russian Windows voice, and an engine, Qwen3-TTS or Pocket-TTS, that cannot speak the line | an NPC speaks a Russian line | the Russian Windows voice speaks it, and Pocket-TTS gets no Russian line as a fallback |
| SPCH-5 | The one when no Windows voice speaks Russian | SPCH-4 without a Russian Windows voice | an NPC speaks a Russian line | the line is shown without sound, and the log names the missing Windows voice once per session |
| SPCH-6 | The one when a Windows voice is chosen | the language `ru`, then `en`, with voices of both languages installed | the companion builds the voice pool and the speech markup | the pool holds only voices of that language, and `xml:lang` is `ru-RU`, then `en-US` |
| SPCH-7 | The one when Windows voices are the engine and none is Russian | the engine `windows`, the language `ru`, and only English Windows voices | the dashboard asks for the voice notes | a note says that no installed Windows voice speaks Russian |
| SPCH-8 | The one when audio goes from 48 kHz to 16 kHz | a 48 kHz tone of 10 kHz, and one of 1 kHz | the companion calls `resample` to 16 kHz | the first comes out at least 40 dB below its input level, and the second within 1 dB of it |
| SPCH-9 | The one when name hints go to the recognizer | name hints switched on, and the NPC `Lucia` nearby, whose name form is `Лусия` | a push-to-talk clip is transcribed with the language `ru`, then with `en` | the prompt is Russian and holds `Лусия`, then `Names: Lucia.` |
| SPCH-10 | The one when Inworld makes a voice in a Russian game | the language `ru`, then `en` | the companion asks Inworld to design a voice | the language code is `ru-RU` with a Russian preview text of 50 to 400 characters, then `en-US` with the preview as before |
| SPCH-11 | The one when Inworld clones a recording | an English and a Russian reference recording | the companion asks Inworld to clone each | the language code is `AUTO`, with which Inworld finds the recording's language |
| SPCH-12 | The one when the player talks over game lines on local Whisper | the provider `whisper_local`, and one game line being transcribed | in turn: a second game line ends, and a push-to-talk clip waits while a third game line ends | neither game line is sent to the recognizer, and each log line names its reason |
| SPCH-13 | The one when speech recognition is a cloud provider | a provider other than `whisper_local`, and two game lines being transcribed | a third game line ends | none: it is transcribed as before |
| SPCH-14 | The one when Windows has no voices | an empty list of Windows voices, and each of the two fallbacks to a Windows voice in `tts.go` | an NPC speaks | an error, and no panic |
| SPCH-15 | The one when AI speech and game lines overlap | one goroutine that plays AI speech and one that checks game lines | both run under the race detector | no race on the time of the last AI speech |
| SPCH-16 | The one when AI voices are muted | a stored voice volume of 0 | ViceNet starts again, the dashboard saves the same volume, and an NPC speaks | the volume is still 0, nothing is heard through any route, and the line takes as long as before. In the settings menu, the step down from 10% leads to 0% |
| SPCH-17 | The one when the voices are muted while lines of the game are due | a person whose voice has too few recordings, a recorded game line already waiting to be spoken, and `bridge_lines` on | the player sets the voice volume to 0, and ViceNet looks for a voice sample, reaches the waiting line and starts to write a reply | nobody is asked to speak a game line, and the waiting line is shown as a subtitle for its usual time |

## Requirements

- Every clip of the game's own speech is recognized as English, and every clip of the player as the chosen language. Check: the tests named for `SPCH-1`.
- Text that consists only of a known Russian junk phrase, whatever its case and end punctuation, is not used, whether it came from push-to-talk, a game line or dictation. A subtitle credit such as `Субтитры сделал` with a name counts as one. The short English entries a player may say, such as `thank you`, apply to game lines only. Check: the tests named for `SPCH-2` and `SPCH-3`.
- A fallback voice never reads a Russian line unless it speaks Russian: the line stays silent. A line in another language that no installed Windows voice speaks takes any installed one. The engine the player chose is not switched. Check: the tests named for `SPCH-4`, `SPCH-5` and `SPCH-6`.
- The dashboard's voice note covers Windows voices. Check: the tests named for `SPCH-7`.
- Lowering the sample rate removes what the lower rate cannot carry. Check: the tests named for `SPCH-8`.
- Name hints are written in the language of the clip. Check: the tests named for `SPCH-9`.
- A designed voice gets the chosen language, and a cloned one the language of its recording. Check: the tests named for `SPCH-10` and `SPCH-11`.
- On local Whisper, at most one game line is transcribed at a time, its slot is held until the transcription ends, and no game line starts while a push-to-talk clip waits or is transcribed. Other providers keep three slots. Check: the tests named for `SPCH-12` and `SPCH-13`.
- A missing Windows voice is an error for the caller to handle. Check: the tests named for `SPCH-14`.
- The time of the last AI speech is read and written under one lock. Check: the tests named for `SPCH-15`, run with `go test -race`.
- A voice volume of 0 mutes every AI voice, the narrator included, and is kept as stored. Check: the tests named for `SPCH-16`.
- At a voice volume of 0 ViceNet asks nobody for a voice sample or for a game line to cover the wait for a reply. A recorded game line chosen as an answer before the mute is not played. Check: the tests named for `SPCH-17`.

## Settings, provider calls and parsers

These requirements cover `config.go`, `pluginhub.go`, `formation.go`, `doclog.go`, `llm.go`, `gemini.go`, `api.go`, `jinja.go`, `yaml.go` and the settings endpoints of `web.go` in `companion/`. They belong to part E, issue #63. `ENG-14` belongs to issue #83, and `ENG-15`, which covers `decisions2.go`, to issue #66. `ENG-16` to `ENG-18`, which cover the speech-style step in `dialect.go`, belong to issue #112. `ENG-19` to `ENG-24`, which also cover the memory search in `memory.go`, belong to issue #142. `ENG-25` belongs to issue #216. A cut answer is one that stopped at its token limit. The good copy is whichever of `config.json` and `config.json.bak` decodes.

## Scenarios

| ID | Example | Given | When (actor and command) | Then (outcome, or "none") |
| --- | --- | --- | --- | --- |
| ENG-1 | The one when old AI call logs pile up | `ai_calls` logs dated today, 14 days ago and 15 days ago, and another file in `logs` | the companion starts | only the log of 15 days ago is deleted |
| ENG-2 | The one when a callback address only looks local | in turn: `http://127.0.0.1.attacker.example/`, `http://localhost.attacker.example/` and `http://localhost@attacker.example/` | a mod sends each as `callbackUrl` | HTTP 400, and no request goes out |
| ENG-3 | The one when a callback address is local | `http://127.0.0.1:9000/cb` and `http://localhost:9000/cb` | a mod sends each as `callbackUrl` | none: the answer is posted there as before |
| ENG-4 | The one when an editor saved the settings with a BOM | a valid `config.json` that starts with the bytes `EF BB BF`, with the language `ru` | the companion loads its settings | every setting is as in the file |
| ENG-5 | The one when `config.json` is cut short | a truncated `config.json` and a `config.json.bak` with an API key | the companion loads and then saves its settings | the settings are those of `config.json.bak`, the damaged file is kept as `config.bad.json`, and the key is in both files |
| ENG-6 | The one when one setting has the wrong type | a `config.json` whose `whisper_port` is a text and whose other settings are valid | the companion loads its settings | the port has its default, and every other setting is as in the file |
| ENG-7 | The one when both copies are damaged | a truncated `config.json` and a truncated `config.json.bak` | the companion loads and then saves its settings | default settings, and the bytes of both damaged files are kept under other names |
| ENG-8 | The one when settings are saved while they are read | one goroutine that saves a plugin's settings on the dashboard, and one that reads settings through `C()` and `Plugin.val` | both run under the race detector | no race and no crash |
| ENG-9 | The one when an event is rendered and streamed at once | an event with nested data | one goroutine renders a trigger from it while another encodes it as JSON | no race, and the event's data is unchanged |
| ENG-10 | The one when a YAML list holds a wrong character | in turn: `tags: [foo: bar]` and `tags: [a}]` | the companion parses each | an error within one second |
| ENG-11 | The one when a provider address is malformed | the base address `http://localhost :1234/v1` | the companion calls the provider for chat, a decision, the voice account, a model download, the list of models and Gemini speech | an error each time, and no panic |
| ENG-12 | The one when a session's settings are written to the log folder | a DevBridge token, an API key, an ElevenLabs key and a Hugging Face token | the companion writes the `-config.json` session log | none of the four is in the file in clear |
| ENG-13 | The one when a model's answer holds only the closing thinking tag | the answer `She is lying.</think>Hey.` | the companion calls `stripThinking` | `Hey.` |
| ENG-14 | The one when the DevBridge token is shown on the dashboard | a stored DevBridge token | the dashboard reads `GET /api/settings`, sends the token field back as it was shown, and then sends a new token, and a mod reads `GET /api/v1/config` | the reply holds the token masked, as it does for the ElevenLabs key, and `GET /api/v1/config` holds no token. The stored token is as before after the first request, and is the new one after the second |
| ENG-15 | The one when a chat model makes a decision | the `decisions` role on a chat provider, with no `max_tokens`, then with 200 | the companion calls `decide` | the request's `max_tokens` is 1024, then 200 |
| ENG-16 | The one when a line is said again in the speaker's own style | the translator role with the limit it ships with, then with 200, then with none | the companion rewrites one line, and then a scene of two lines | the request's `max_tokens` is 1024, then 200, then absent |
| ENG-17 | The one when the rewritten line is cut at the token limit | a line, and in turn: a rewrite the provider ends with `finish_reason` `length`, and one with no `finish_reason` that used every token of the limit | the companion rewrites the line, and then a scene that ends with it | the line, and the scene, are spoken as first written |
| ENG-18 | The one when nothing says that the rewritten line was cut | a line of 70 characters and the rewrite `Эй,`, the same line and a whole rewrite, the line `Да, конечно, я всё понял.` and the rewrite `Ага.`, a short line after a beat of 60 characters and its rewrite without the beat, and any line and an empty answer | the companion rewrites each line, and a scene that ends with the first | the first line and its scene stay as first written, the whole rewrite, `Ага.` and the rewrite without the beat are spoken, and the line with the empty answer stays |
| ENG-19 | The one when a model spends its whole token limit on thinking | a role with a limit of 100, then of 1024, and a model whose first answer is empty and cut, or holds only an unclosed `<think>` text and is cut, and whose second answer is `ferry, Leon` | the companion asks the model once through that role | two requests, with a `max_tokens` of 100 and 1124, then of 1024 and 2048, and the answer is `ferry, Leon` |
| ENG-20 | The one when a model is known to think first | a model whose empty answer was cut at a limit of 100, and the same model name at another provider | the companion asks the model through a role with a limit of 256, another model at the same provider, and the same model name at the other provider | one request each, with a `max_tokens` of 1280, 256 and 256 |
| ENG-21 | The one when the second answer is empty as well | a model whose answers are all empty and cut, and a role with a limit of 100 | the companion asks the model twice | two requests for the first question and one for the second, and each answer is empty |
| ENG-22 | The one when an answer needs no second request | in turn: a whole answer, a cut answer with text, an empty answer the model ended itself, and an empty cut answer from a role with no limit | the companion asks each model twice | one request each time, and the second request's bytes equal the first's |
| ENG-23 | The one when the search for memories is slow | a person with a memory, the Memory Search Query setting on, and in turn: a model that gives no answer, a model whose first answer is empty and cut and whose second never comes, and the `meta` role with a time limit of one second and a model that gives no answer | the companion looks up the person's memories for a line | the memory is found by the line itself, within 3 seconds, 3 seconds and one second |
| ENG-24 | The one when the provider has its own setting for thinking | the model `gpt-5` at `openai`, a chat model at `openai` and a model at `deepseek`, each with a limit of 100 and a whole answer | the companion asks each | `max_completion_tokens` of 1124 with `reasoning_effort` `minimal`, `max_completion_tokens` of 100, and `max_tokens` of 100 with `thinking` `disabled` |
| ENG-25 | The one when the rewrite leaves out the notes | a line of Russian notes and then a sentence, longer than twice the sentence plus 40 characters, and in turn: a rewrite of the sentence alone, and a rewrite that stops inside the notes | the companion rewrites the line | the first rewrite is spoken, the second is refused |

## Requirements

- An `ai_calls` log is deleted at start when its date is more than 14 days ago. Check: the tests named for `ENG-1`.
- A callback goes only to an address whose host is exactly `127.0.0.1` or `localhost`. Check: the tests named for `ENG-2` and `ENG-3`.
- Loading settings never replaces the only good copy. A byte order mark is ignored, a setting with the wrong type loses only itself, and a file that does not decode falls back to `config.json.bak` before the defaults. Check: the tests named for `ENG-4`, `ENG-5`, `ENG-6` and `ENG-7`.
- A copy of the settings shares no map with the original. Check: the tests named for `ENG-8`, run with `go test -race`.
- Rendering a trigger changes nothing in the event. Check: the tests named for `ENG-9`, run with `go test -race`.
- The YAML parser ends on every input. Check: the tests named for `ENG-10`.
- A request that cannot be built is returned as an error. Check: the tests named for `ENG-11`.
- The session's settings log holds no secret in clear. Check: the tests named for `ENG-12`.
- Text up to a closing thinking tag is not spoken. Check: the tests named for `ENG-13`.
- `GET /api/settings` and `GET /api/v1/config` hold no API key and no token in clear, and a masked token sent back changes nothing. Check: the tests named for `ENG-14`.
- A decision asked from a chat model has room for a model that thinks before it answers: 1024 tokens where the role sets no `max_tokens`. A role's own `max_tokens` of 60 or more is kept. Check: the tests named for `ENG-15`.
- The speech-style step asks for at least 1024 tokens where its role has the limit it ships with. Any other `max_tokens` the role sets is kept, and a role with none sends none. Check: the tests named for `ENG-16`.
- A rewritten line that stopped at the token limit is never spoken: the line stays as first written. Check: the tests named for `ENG-17`.
- A rewritten line is refused when the line as first written is longer than twice the rewrite plus 40 characters, unless the rewrite matches the end of that line and not its start. A match is a `grSimilar` of 0.5 or more with the last or the first piece of the line, each piece as long as the rewrite plus 20 characters. Beats between asterisks do not count. The same holds for each line of a scene, and a scene with a refused or cut line keeps every line as first written. Check: the tests named for `ENG-17`, `ENG-18` and `ENG-25`.
- A request with a token limit that did not yet get the 1024 tokens of the next line is sent once more, with 1024 tokens on top of that limit, when its answer is empty and cut. An empty answer in pieces follows `TALK-41` instead. Both requests together stay within the role's time limit. With less than one second of it left there is no second request. Check: the tests named for `ENG-19` and `ENG-21`.
- From the first empty cut answer to a request with a token limit until the companion closes, every request with a token limit to that model at that provider asks for 1024 tokens more. This also applies to the limits that `ENG-15` and `ENG-16` name. Check: the tests named for `ENG-20`.
- Every other request is sent once, without these 1024 tokens. A provider's own setting for thinking stays in every request. Check: the tests named for `ENG-22` and `ENG-24`.
- The model's search query for memories delays a reply by at most 3 seconds, or by the `meta` role's time limit where that is shorter. After that the memories are searched by the line itself. The wait for the game to be played, before a request is sent, does not count. Check: the tests named for `ENG-23`.

## Saved people, relations and memories

These requirements cover the save files of people and their stores, and `memory.go`, in `companion/`. They belong to part F, issue #64. `STORE-23` to `STORE-29` also cover `bios.go`, `persist.go`, `npcs.go`, `web2.go`, `web3.go`, `dynamicbio.go`, `relations.go`, `awareness.go`, `bizevents.go`, `ordeal.go`, `plugin_intel.go`, `plugin_kidnap.go` and `plugin_fightsum.go`, and belong to issue #83. `STORE-30` and `STORE-31` cover `quest_store.go`. `STORE-32` covers `quest_intel.go`, `quest_phase23.go` and `quest_manager.go`. A store is one of `memories.json`, `npcs.json`, `relationships.json`, `knowledge.json`, `chain.json`, `quests/quests.json` of `quest_store.go`, and the files of `phone.go`, `employees.go`, `intel_crime.go`, `plugin_hearts.go`, `plugin_sever.go`, `meetup.go`, `plugin_agency.go` and `weapongive.go`. A chain is one save with its own stores. `knowledge.json` is the one store all chains share. The configured embedding model is the provider's, or the offline embedder `local-hash-384` where no provider is configured.

## Scenarios

| ID | Example | Given | When (actor and command) | Then (outcome, or "none") |
| --- | --- | --- | --- | --- |
| STORE-1 | The one when the embedding provider fails once | a remote embedding provider that fails, then answers | the companion saves a memory during the failure, and the provider answers later | the memory first has the offline vector, and within 10 minutes of the provider's recovery the provider's vector and model name, without a restart |
| STORE-2 | The one when re-embedding fails | memories saved with another model than the configured one, and a provider that fails on some of them | the companion re-embeds | each memory that failed keeps its text, vector and model name, no memory is lost, and those are tried again within 10 minutes |
| STORE-3 | The one when a player goes back to the offline embedder | memories with a remote model's vectors, and no provider configured | the companion re-embeds | each memory has its offline vector, and a query that shares its words recalls it |
| STORE-4 | The one when memories cannot be written | a memory file that cannot be written, holding older memories | the companion saves, and saves again once the file can be written | the first save logs the error and leaves the older file whole, and the second writes every memory |
| STORE-5 | The one when Russian word forms meet the offline embedder | none | the companion calls `localEmbed` on `машина` and `машину`, and on `и деньги на столе` and `деньги столе` | equal vectors in each pair |
| STORE-6 | The one when a save file is damaged | for each store in turn, a file cut short, and for `knowledge.json` also one with a trailing comma | the companion loads the store and saves it | the damaged bytes are kept in a file whose name adds `.bad`, an earlier `.bad` file is kept too, and the log and the Live Feed name the file |
| STORE-7 | The one when the disk is full | a store with a good file, and a write that fails | the companion saves the store | the good file is unchanged, and the log names the error |
| STORE-8 | The one when several savers write at once | four goroutines that call `saveNPCStore` 300 times | they run together | `npcs.json` is valid JSON after each round |
| STORE-9 | The one when a store file holds `null` | `relationships.json` with the content `null` | the companion loads it and calls `bumpRelation` | the relation is stored, and no panic |
| STORE-10 | The one when the player switches chains | chain one and chain two, each with its own employees, romances, debts, meet-ups and agency data, with changes in chain one not saved yet | the player switches to chain two, and each store is saved | each chain's files hold that chain's own data, chain one's last changes included, and `knowledge.json` is unchanged |
| STORE-11 | The one when the new chain has no files | STORE-10, and a chain three with no files | the player switches to chain three | its own stores are empty, and `knowledge.json` and the loaded knowledge entries are unchanged |
| STORE-12 | The one when the persistent counter restarts | an `npcs.json` that holds `vn-0001` and `vn-0002`, and a lost `chain.json` | a new person is made persistent | they get `vn-0003`, and the two others are unchanged |
| STORE-13 | The one when a person changes while a prompt reads them | one goroutine that sets a person's metadata, traits and nicknames, and one that reads them through `npcSnapshot` and `allNPCs` | both run under the race detector | no race and no crash |
| STORE-14 | The one when the player asks about lore in Russian | the language `ru` | the player says `что там с копами, деньгами и ураганом?` | the prompt has the lore and knowledge entries that `what about the cops, money and the hurricane?` brings |
| STORE-15 | The one when a loved one becomes persistent | a passer-by who dates the player and owes them money | the passer-by is made persistent | the romance and the debt are found under the new key, and not under the old one |
| STORE-16 | The one when a bio cannot be written | a person with a full bio, and a provider that fails | the person is made persistent | the bio is unchanged |
| STORE-17 | The one when relations are saved | relations of two known people and one between people who cannot come back | the companion loads the relations, saves, and saves again with no change | the last pair is gone after the first save, and the second writes no file |
| STORE-18 | The one when the player's name is read often | none | the companion calls `playerName` | the setting is read without a copy of all settings |
| STORE-19 | The one when a debt has words in it | none | the model writes a loan of `500 долларов`, then of `500.00` | $500 each time |
| STORE-20 | The one when a story must wait | a revenge story that is due while the player drives, or is indoors | the companion checks the story, and again once the player is on foot outside | the story is not used up by the first check, and starts at the second |
| STORE-21 | The one when a crime's age is told | a crime of three hours ago | the companion builds the prompt text | `3 hours ago`, with one `ago` |
| STORE-22 | The one when a suggestion arrives during a check | an open agency suggestion, and an AI check of the open ones that takes a while | the player adds a suggestion before the check ends | both the kept ones and the new one are open |
| STORE-23 | The one when a reply comes after the chain was switched | a request for a bio, for a persona and for an agency suggestion about a person of one chain | the player switches to a chain with another person under the same key before each reply | that person, and the new chain's agency suggestions, stay as they were |
| STORE-24 | The one when other ages are told | a sighting, a business event, a last meeting, a fight, a kidnapping and an ordeal, each some minutes old, and then each just made | the companion builds each text | each older one has one `ago`, and each new one says `just now` without it |
| STORE-25 | The one when a line is said to oneself or into a phone | none | an NPC's line has the target `self`, then `phone` | no relation is made for either |
| STORE-26 | The one when a look is described while the chain is switched | a request to describe a person of one chain | the player switches to a chain with another person under the same key before the description comes | the request fails with HTTP 409, and that person stays as they were |
| STORE-27 | The one when a request starts during the switch | two chains, each with its own person, memory and relation under the same key | requests read the chain's name and then the person, their memories and their relations while the player switches back and forth | each request sees only what belongs to the chain it read |
| STORE-28 | The one when a daily bio comes after the chain was switched | dynamic bios on, and a daily bio being written for a person of one chain | the player switches to a chain with another person under the same key before it comes | that person keeps their bio, and their own daily bio can still be written the same day |
| STORE-29 | The one when a save has nothing to remember | a chain with no memory and no knowledge entry | the dashboard reads `GET /api/fw/memory` | `npcs` and `knowledge` are each `[]` |
| STORE-30 | The one when jobs change during a switch of chains | chain one with three jobs, whose last answer is not saved yet, and chain two with one job of its own | the player switches to chain two while jobs of chain one are changed and saved, and is then offered a job | the `quests.json` of each chain holds only that chain's jobs, chain one's last answer included. The new job's ID and message ID follow the last ones of chain two |
| STORE-31 | The one when the new chain has no jobs | STORE-30, and chain three with no `quests.json` | the player switches to chain three, and is then offered a job | no job of another chain is listed or shown on the phone, and the new job is `quest_000001` |
| STORE-32 | The one when a job's AI reply comes after the chain was switched | in turn: a job the AI is writing for a person of chain one, a step of chain one's job `quest_000001` that waits for the AI's yes or no, and a text a person writes after a silent no, which the AI is still writing | the player switches to a chain with another person under the same key and its own `quest_000001` before each reply | no job is created in the new chain, its `quest_000001` keeps its step as it was, and no text is sent or stored in the new chain |

## Requirements

- A memory whose model name differs from the configured embedding model is re-embedded, and its vector and model name change together and only after the new vector arrived. Check: the tests named for `STORE-1`, `STORE-2` and `STORE-3`.
- Memories count as saved only after the file was written. Check: the tests named for `STORE-4`.
- The offline embedder leaves out common Russian words and matches a Russian noun's forms, as it does for English. `tokens()` still returns Russian words whole. Check: the tests named for `STORE-5` and `MEM-1`.
- No load or save of a store replaces the only good or the only damaged copy of its file. A store is written to a file of its own first, under a lock, and takes the store's name only after a complete write. Check: the tests named for `STORE-6`, `STORE-7`, `STORE-8` and `STORE-9`.
- A switch of chains saves the old chain's stores into its own files and loads or empties each of them for the new one. The shared `knowledge.json` is left as it is. Check: the tests named for `STORE-10` and `STORE-11`.
- Jobs belong to one chain, with the numbers their IDs are made from. They take part in a switch of chains, and are written and read, as the other stores are. Check: the tests named for `STORE-6`, `STORE-7`, `STORE-10`, `STORE-30` and `STORE-31`.
- A job the AI writes, the AI's answer about a job's step, and a text the AI writes after a silent no are dropped where the chain was switched before the reply came. Check: the tests named for `STORE-32`.
- A new persistent person never takes a key in use. Check: the tests named for `STORE-12`.
- A copy of a person shares no map with the stored one. Check: the tests named for `STORE-13`, run with `go test -race`.
- Russian words for the topics of the lore and knowledge keywords find the same entries as the English ones. Check: the tests named for `STORE-14`.
- Becoming persistent keeps a person's romance, debts and bio. Check: the tests named for `STORE-15` and `STORE-16`.
- Relations of people who cannot come back, who are not stored and whose key starts with neither `vn:` nor `pc:`, are dropped at load, and unchanged relations are not written. Check: the tests named for `STORE-17`.
- `playerName` copies no settings. Check: the tests named for `STORE-18`.
- A sum with a currency word or decimals is read as its number. Check: the tests named for `STORE-19`.
- A story is used up when it starts. Check: the tests named for `STORE-20`.
- Crime ages and agency suggestions are kept as they are meant. Check: the tests named for `STORE-21` and `STORE-22`.
- A reply is stored only in the chain it was asked for. Check: the tests named for `STORE-23`.
- An appearance and a daily bio are replies too, and a dropped daily bio does not use up the day of the person in the new chain. Check: the tests named for `STORE-26` and `STORE-28`.
- The chain's name and its people change in one step, and the old chain's memories and relations are removed in the same step, so no request pairs one chain's name with another chain's data. Check: the tests named for `STORE-27`.
- Every age is told with at most one `ago`. Check: the tests named for `STORE-24`.
- A relation is made only between people. Check: the tests named for `STORE-25`.
- `GET /api/fw/memory` gives an empty list of people or of knowledge as `[]`. Check: the tests named for `STORE-29`.

## Story leads stay themselves

These requirements cover `persist.go`, `npcs.go`, `memory.go`, `fork_leads.go` and `fork_lead_traces.go`, in `companion/`. A story lead is Lucia Caminos or Jason Duval, recognized by the game's character hash. A hash alone makes nobody a lead: ordinary people the game made carry one too. Here, persistent means having a ViceNet ID. An invented name is a full name, in Latin letters and of two words or more, that memories in a lead's own store carry as `actor_name` and that shares no word with the lead's name.

## Scenarios

| ID | Example | Given | When (actor and command) | Then (outcome, or "none") |
| --- | --- | --- | --- | --- |
| LEAD-1 | The one when a lead gets to know a persistent person | Lucia's record, and a persistent person she gets along with | their acquaintance passes the level that makes others persistent, or the companion calls `persistNPC` with her record key | she has no ViceNet ID, her record is unchanged, no profile is requested, and the ID counter of `chain.json` is unchanged |
| LEAD-2 | The one when a protected person is named by a record key | a person in the world whom the game marks as protected, whose record key differs from their entity reference | the companion calls `persistNPC` with the key, then with the entity reference | an error each time, and no ViceNet ID |
| LEAD-3 | The one when an ordinary person gets to know a persistent one | two ordinary people, one of them persistent | their acquaintance passes the level | the other one becomes persistent |
| LEAD-4 | The one when a save already holds a renamed lead | an `npcs.json` in which Lucia, or Jason, has a ViceNet ID, an invented name, and a biography, birth date and look written after they got the ID | the companion loads the save, writes it and loads it again | after each load they are `Lucia Caminos`, or `Jason Duval`, without the ID, its date and reason, the biography and its occupation, the birth date, the nickname and the look. Their age, history, memories, relations, contact, voice and car are as before, they are still kept in the save, and the freed ID is given to nobody |
| LEAD-5 | The one when the player wrote part of it | renamed leads with a biography last saved by the player or a mod, one older than the ID, a birth date and nickname saved in the dashboard's form, and a home and workplace the player set | the companion loads the save | each of these values is kept, and each lead has their own name |
| LEAD-6 | The one when nothing is wrong | a lead without a ViceNet ID, and an ordinary persistent person with a character hash | the companion loads the save | both records are as they were |
| LEAD-7 | The one when what was saved under an invented name is still there | a save in which a lead has their own name again, whose history lines, memories and thoughts, other people's records and memories, and romances hold the invented full name | the companion loads the save, writes it and loads it again | after the first load each of these places has the lead's name, no record or entry is gone, a changed memory is found by the lead's name, and one log line per invented name gives it and the counts. The second load changes nothing and writes no such line |
| LEAD-8 | The one when someone else has the invented name | the same save, and another person, or the player, with that full name | the companion loads the save | everything is as it was |
| LEAD-9 | The one when a lead was saved under a form of their own name | memories in Lucia's store with the `actor_name` `Lucia`, `Lucia M. Caminos`, `Лусия Каминос`, none, or a single other word | the companion loads the save | everything is as it was |
| LEAD-10 | The one when the repair is cut short | the save of `LEAD-7`, and `npcs.json` or `plugin_hearts.json` cannot be written | the companion loads the save | the memories keep the invented name, the log says that the repair is tried again, and the next load that can write finishes it |
| LEAD-11 | The one when only the invented first name stands there | the save of `LEAD-7`, with the first name alone in the lead's own history, memories, thoughts and diary, in memories that name the lead in full elsewhere, and in other people's texts | the companion loads the save | the lead's first name replaces it in the first two. It stays in other people's texts, and everywhere where another person or the player has that first name or where the lead's own texts also hold it as an ordinary word in lower case |
| LEAD-12 | The one when the files from before are kept | the save of `LEAD-7`, and in turn a file whose copy cannot be written, a save already repaired, and a second save of the same kind | the companion loads each save | before anything is rewritten, `npcs.json`, `plugin_hearts.json` and `memories.json` are copied within the save's own folder, with `.before-lead-names` added to the name, and the log line of `LEAD-7` names the copies. Where a copy cannot be written, nothing is rewritten, the copies just made are removed, the log says that the repair is tried again, and the next load that can write finishes it. A copy that exists stays as it is and does not stop a repair. Each save has its own copies |

## Requirements

- A story lead, and a person in the world whom the game marks as protected, never becomes persistent, whichever way the person is named. Check: the tests named for `LEAD-1` and `LEAD-2`.
- Everyone else becomes persistent as before. Check: the tests named for `LEAD-3`.
- A lead that a save holds as a persistent person is put right at load, once. What the lead lived through stays, and so do the values `LEAD-5` names. A name typed for a lead gives way to the game's name, and a biography the AI rewrote after the ID was given is removed. Check: the tests named for `LEAD-4` and `LEAD-5`.
- No other record is changed by that. Check: the tests named for `LEAD-6`.
- At load, what was saved under an invented name gets the lead's name, in every text of `npcs.json` other than the voice and the `meta` values mods store, in `memories.json` and in `plugin_hearts.json`. Nothing is deleted. Check: the tests named for `LEAD-7`.
- A name that another record, the player or another person's memory store has is not replaced. Check: the tests named for `LEAD-8`.
- A form of the lead's own name is no invented name. Check: the tests named for `LEAD-9`.
- `memories.json`, the only place that tells which name was invented, changes only after the other files are written. Check: the tests named for `LEAD-10`.
- The invented first name alone is replaced only in texts of or about the lead, where nobody else has it and it is no ordinary word there. Check: the tests named for `LEAD-11`.
- What the repair rewrites is copied first, once for each save. Check: the tests named for `LEAD-12`.

## A companion's body under the kept outfit

These requirements cover `outfitKeepTick`, `bodyRepair` and `respawnOwnLook` in `companion/outfits.go`, and `companion/fork_outfitkeep.go`. They belong to issue #106. The body is what the game lists on a person that is not clothing: head, hair, hands, skin. A part is missing when it is not on them and fewer other parts than are missing were put on by the game. The kept outfit is the set of clothes a companion is put back into. A check is one pass over the companions near the player who have a kept outfit, at most one in 40 seconds, and at least two minutes lie between two repairs of one person that checks start. No check looks at a companion who is dead, in a fight, dressed for the place or tagged by another mod, at one whose kept outfit the game refused three times, or at anyone while companions don't keep their outfit. A fresh copy is the same person made anew in the look they were first seen in.

## Scenarios

| ID | Example | Given | When (actor and command) | Then (outcome, or "none") |
| --- | --- | --- | --- | --- |
| KEPT-1 | The one when the kept outfit costs the body for good | a companion on foot whose kept outfit has a jacket that takes the head off, and the game does not put the head back on the same person | a check puts the kept outfit back on | the companion ends whole after two fresh copies, in the clothes of the first look, and keeps those clothes |
| KEPT-2 | The one when the body comes back and the jacket falls off | the same companion, and the game drops the jacket once the head is back on | a check puts the kept outfit back on | the companion ends whole, keeps what they have on, and later checks change nothing |
| KEPT-3 | The one when the head is under a hat | the companion of KEPT-1 who wears the hat of the first look | two checks pass | the companion ends whole, in the clothes of the first look with its hat |
| KEPT-4 | The one when the companion sits in a vehicle | a companion in a vehicle, with part of the body missing | checks pass in the vehicle, and one after getting out | nothing is changed in the vehicle, and the companion is whole after the check outside |
| KEPT-5 | The one when the companion was already broken | a companion with part of the body missing who wears exactly the kept outfit | a check passes | the companion ends whole after one fresh copy |
| KEPT-6 | The one when a hat hides the hair | a whole companion whose kept outfit has a hat, and the game does not list the hair under it | checks pass | the hat is taken off once and comes back with the next check, no fresh copy is made, and later checks change nothing |
| KEPT-7 | The one when the companion has another head | a companion whose head is not the one in the record | checks pass | none |
| KEPT-8 | The one when no first look is known | a companion with part of the body missing whose first look was never read | six checks pass | three repairs are tried, each puts the body on twice, and none is tried after them |
| KEPT-9 | The one when the hat is not in the first look | the companion of KEPT-2 who wears a hat that the first look does not have | two checks pass, then one more | the companion ends whole, with no fresh copy, and has the hat on again |
| KEPT-10 | The one when a hat that hides the hair is on | the companion of KEPT-6 with the hat back on, who then loses the head | a check passes, then one more | the companion ends whole and has the hat on again |
| KEPT-11 | The one when the body is lost again later | a whole companion after three repairs | a check passes, the head is lost, and a check passes | the companion ends whole |
| KEPT-12 | The one when the hat was taken off and nothing helps | the companion of KEPT-8 who wears a hat that is in the kept outfit | six checks pass | three repairs are tried, the one that takes the hat off included, each puts the body on twice, and the hat is on again |

## Requirements

- A companion whom a check looks at and whose body is not whole is repaired, whatever took the part and whenever that was. A part that was found hidden under a hat, a helmet or a mask is not looked for under one again until the program restarts. Check: the tests named for `KEPT-1`, `KEPT-3`, `KEPT-4`, `KEPT-5` and `KEPT-10`, and in game with a companion who lost his body.
- A set of clothes that cost a companion part of the body is not put back on. Check: the tests named for `KEPT-1` and `KEPT-2`.
- A hat that was taken off to look at the head comes back, unless it was taken off for a missing part once before in the same run of the program. Check: the tests named for `KEPT-6`, `KEPT-9`, `KEPT-10` and `KEPT-12`.
- A whole companion is not repaired. Check: the tests named for `KEPT-6` and `KEPT-7`.
- A repair that does not help is tried at most three times. One repair puts the body on at most twice, and the second time only where a part is still missing after the first. The count starts again once the companion is whole. Check: the tests named for `KEPT-8`, `KEPT-11` and `KEPT-12`.

## Russian orders and values

These requirements cover what the player asks for and what the model writes into an action, in `companion/`: `actions.go`, `attackorder.go`, `goover.go`, `buckmoney.go`, `later.go`, `biorotate.go`, `clothmatch.go`, `outfits.go`, `i18n.go` and the fork files that hold the Russian forms. They belong to part G, issue #65. `RUORD-36` to `RUORD-43` cover `bizevents.go`, `quest_intel.go`, `quest_presence.go` and `quest_manager.go`, and belong to issue #175. `RUORD-44` covers `workduty.go` and belongs to issue #174. `RUORD-45` to `RUORD-60` cover `rumors.go`, `namesnpc.go`, `quest_phase45.go`, `quest_intel.go` and `phone.go`, and belong to issue #199. English lines give the same results as before unless a line below says otherwise.

| Pattern variable | A Russian line that matches | A Russian line that does not |
| --- | --- | --- |
| `provokeRe` | `Я тебя убью` | `Я тебя люблю` |
| `backTalkRe` | `Ты об этом пожалеешь` | `Я об этом не жалею` |
| `jobOfferRe` | `Хочешь работать на меня?` | `Я сегодня на работе` |
| `whisperRe` | `*шёпотом* эй` | `*кричит* эй` |
| `getOutRe` without `getOutNotRe` | `Вылезай, приехали` | `Не вылезай пока` |
| `driveNagRe` | `Помедленнее, ты нас угробишь!` | `Красивая машина` |
| `redNagRe` | `Ты проехал на красный!` | `Мне идёт красный` |
| `pfSelf` with `pfTopic` | `Меня зовут Люсия` | `Его зовут Марко` |
| `kissRe` without `beatNoRe` | `*целует тебя*` | `*отказывается целовать*` |
| `hugRe` without `beatNoRe` | `*обнимает тебя*` | `*не даёт себя обнять*` |
| `groupLineRe` | `Ребята, пошли` | `Пошли` |
| `comeAlongAsk` | `Пойдём со мной` | `Я пойду домой` |
| `comeAlongYes` without `comeAlongNo` | `Ладно, пошли` | `Не пойду` |
| `comeAlongNo` | `Нет, я останусь` | `Ладно, пошли` |
| `flirtLineRe` | `Ты такая красивая` | `Какая сегодня погода` |
| `hostileMemRe` | `Он угрожал мне` | `Он помог мне` |
| `gunHandRe` with `gunWordRe`, without `gunRefuseRe` | `Держи пистолет` | `Нет, мне не нужен пистолет` |

## Scenarios

| ID | Example | Given | When (actor and command) | Then (outcome, or "none") |
| --- | --- | --- | --- | --- |
| RUORD-1 | The one when the player gives an order in Russian | none | the player says, in turn, `Стреляй в него!`, `Успокойтесь, хватит драться!`, `Хватит, прекратите` and `Дай свой номер` | the actions `AttackTarget`, `StandDown`, `StandDown` and `GiveContactToPlayer` are offered to the model |
| RUORD-2 | The one when a Russian line only looks like an order | none | the player says, in turn, `Не стреляй!`, `Он стрелял в меня` and `Какой у дома номер?` | neither `AttackTarget` nor `GiveContactToPlayer` is offered |
| RUORD-3 | The one when a change would undress a person under 18 | a person whose recorded age is 16, then 17, in a shirt and trousers, and in a second case in a dress | an action by the person or by an adult asks for, in turn, `TakeOffClothes`, `RemoveOutfit`, `ChangeOutfitItem` with the shirt under `off`, `CopyOutfit` from someone in underwear, and `WearClothes` with `a red bikini`, `a black bra` and, over the dress, `a white t-shirt`, and the outfit rule `Beach and pool` applies, and, in a third case, for the person in jeans and no top, `ChangeOutfitItem` with the jeans under `off` and `TakeOffAccessory` with `pants` | each change is refused, and the clothes are unchanged |
| RUORD-20 | The one when a person under 18 changes a jacket | the person of RUORD-3 | `WearClothes` asks for `a blue jacket and a cap` | none: the change is made as before |
| RUORD-21 | The one when a person under 18 is asked to wear the `sexy` style | the person of RUORD-3 | the dashboard asks for the style `something sexy`, `WearClothes` for `a slutty black dress` and `откровенное платье`, `ChangeOutfitItem` for `a sexy dress` under `wear` with `jacket` under `off`, and `ChangeOutfit` for `something sexy` and `something for hot weather` with no pieces, and for `something seductive` with the pieces `black t-shirt, black jeans` | each change is refused, and the clothes are unchanged |
| RUORD-22 | The one when a style word means something else or the person is an adult | the person of RUORD-3, a person whose recorded age is 18, and a person with a guessed age of 34 while quick bios are off | for the first, `WearClothes` asks for `a hot pink t-shirt`, and `ChangeOutfit` for `something for hot weather` with the pieces `white t-shirt, denim shorts`. For each of the others, the dashboard asks for the style `something sexy` | none: each change is made as before |
| RUORD-23 | The one when a person's age is not recorded | in turn, a person with no age, and a person with a guessed age of 34. Neither is persistent, has a bio or a quick bio, or has a ped model or population group with an age band. Quick bios are on, and the `meta` role is usable | `TakeOffClothes` runs, then the dashboard asks for the style `something sexy`, then `WearClothes` asks for `a blue jacket` | the first two are refused, and the jacket goes on |
| RUORD-24 | The one when a birth date makes a person under 18 | in turn, a person with a guessed age of 20 whose bio gives a birth date 16 years ago, a persistent one whose own record gives it, and one whose bio and record give a birth date a little over 18 years ago | the dashboard asks for the style `something sexy` | the first two are refused, and the third is dressed |
| RUORD-25 | The one when a job would put a whole outfit on a person under 18 | an employee whose recorded age is 16, then 17, then unknown, near the player and then away. Their role's outfit is stored as a whole look, and in a second case they are told to dress like someone in underwear | the job's outfit is put on. In a third case, the role is `Sexy waitress` and its outfit is stored as pieces | each is refused: the clothes and the stored outfit are unchanged. An employee whose recorded age is 18 is dressed |
| RUORD-26 | The one when a person under 18 comes back after a job | an employee whose recorded age is 17 and whose record holds the whole outfit of the job, put on while ViceNET took them for an adult | the person is brought in again, or is hired again with `None` or the role's outfit and then brought in, and then is let go | the game picks their look, not the job's outfit. Once let go, their own pieces go back on, and the outfit they had before the job is the stored one |
| RUORD-44 | The one when a work outfit is not on a person under 18 | an employee on duty whose recorded age is 17, dressed in their own clothes, near a second person. Their role's outfit is stored as pieces: in turn, an ordinary shirt and trousers, those and a bikini bottom, and a shirt and trousers of the other sex. In a fourth case they were told to dress like somebody | the job's outfit is put on, and the companion builds `onDutyNote` for both people and `workOutfitNoteFor` for the employee | for the ordinary outfit, the notes say that the employee is in a work outfit, and the employee's own note names its pieces. For the others, no note mentions a work outfit. For an employee whose recorded age is 18, the outfits keep their notes |
| RUORD-4 | The one when a sum is said in Russian | none | the companion reads `отправлю 100 000`, `держи 5 тысяч`, `50 тысяч`, `100к`, `50 000 долларов` and `2 миллиона` | 100000, 5000, 50000, 100000, 50000 and 2000000 |
| RUORD-5 | The one when a plan is made in Russian | the game time July 3, 14:00 | the companion calls `parseWhen` on `завтра в 21:00`, `через 2 часа` and `в 9 вечера` | July 4 21:00, July 3 16:00 and July 3 21:00 |
| RUORD-6 | The one when an NPC refuses a plan in Russian | an NPC line that comes with a meeting action | the line is `Не, сегодня не могу.`, then `Извини, я занят.`, then `Да, могу, до встречи` | the action is dropped for the first two and runs for the third |
| RUORD-7 | The one when the player asks where an NPC lives | an NPC with a home address in the bio | the player says `Где ты живёшь?` | the address is in the prompt, as for `where do you live?` |
| RUORD-8 | The one when Russian lines meet the behaviour patterns | the table of pattern variables | the companion matches both lines of each row, and one English line that matched before | the first line matches, the second does not, and the English one matches |
| RUORD-9 | The one when words repeat in Russian | two NPC lines that share only `сейчас`, `просто` and `может` | the companion looks for repeated content with `grCommonRuns` and `contentStop` | none is found |
| RUORD-10 | The one when clothes and weapons are named in Russian | the real clothes catalogue | the companion looks up `чёрная футболка` and `красная шляпа`, and reads the item `пистолет` | the same pieces as for `black t-shirt` and `red hat`, and the item counts as a gun |
| RUORD-11 | The one when the model is told which language to write in | the language `ru` | the companion builds `langNote` | it asks for item and clothing values in English, and for a diary in Russian even where another instruction asks for English |
| RUORD-12 | The one when a save chain has a Cyrillic name | none | the player makes the chains `Лючия`, `Прохождение 2` and `Сейв 2`, and saves a trigger named `Приветствие` | three separate chains under those names, and a saved trigger |
| RUORD-13 | The one when a name tries to leave its folder | none | the names `../x` and `..\x` are given for a chain and for a trigger file | the chain is `x`, the trigger name is refused, and no file outside the folder is touched |
| RUORD-14 | The one when an order's description matches nobody | the player aims at one person while another stands nearer | the model runs `AttackTarget` with `the guy in the hat`, then with `Марко`, a name nobody has | the person aimed at is attacked both times |
| RUORD-15 | The one when nobody fits at all | nobody in the player's aim | the model runs `AttackTarget`, then `GoOver`, with `раненая женщина` while only healthy men are near | not found, and nobody is attacked or approached |
| RUORD-27 | The one when an order names a person in a Russian case form | the language `ru`, and near the companion `Herman Black`, whose name form is `Герман Блэк`, and a nearer man | the model runs `AttackTarget`, then `GoOver`, with `Германа`, `Герману Блэку`, `мужика Германа`, `раненого Германа` and `того парня` | Herman for the first three, nobody for the fourth, the nearer man for the last |
| RUORD-28 | The one when the model reads what a person did lately | a person who ran `WaitHere` 3 minutes ago and `GetInCar` just now | the companion builds `recentActsNote` | it says `3 minutes ago` and `just now`, with no second `ago` |
| RUORD-29 | The one when a change of clothes or a nickname names a person in a Russian case form | the language `ru`, the player `Jason` (`Джейсон`), near the companion `Herman Black` (`Герман Блэк`), and `Dana Reed` (`Дана Рид`), whom the companion knows and who is away | the model names, for `CopyOutfit` and `GiveNickname`, `Германа`, `Герману Блэку`, `Джейсону`, `Дану` and `тому`. In a second case, clothes are copied to or from a person with an empty ID | Herman for the first two, the player for the third, nobody for `тому`. `Дану` gets the nickname, and no clothes are copied from her. In the second case, nobody's clothes change |
| RUORD-30 | The one when an order names a person by a misheard name | the language `ru`, and near the companion `Lucia Caminos` (`Лючия Каминос`), `Herman Black` (`Герман Блэк`) and a nearer man | the model runs `AttackTarget`, then `GoOver`, with `Люсю`, `Лусии`, `Гермонна`, `ту машину` and `того парня` | Lucia for the first two, Herman for the third, nobody for the fourth, the nearer man for the last |
| RUORD-16 | The one when a line starts with a time or a word and a colon | none | the companion calls `cleanSpeech` on `9:30, не опаздывай.`, `Слушай: я занят.` and, for the NPC `Mia`, `Mia: hey` | the first two whole, and `hey` |
| RUORD-17 | The one when a sum has a separator or is a large number | none | the model writes the amount `1,000` for `BuckPlayer`, and the JSON number `1500000` | 1000, and the text `1500000` |
| RUORD-18 | The one when a man's clothes hold a woman's word | a man, and the catalogue without Hot-CofVIe | the companion checks a bracelet, dress pants and an item of the category `Dresses` | the first two fit him, the third does not |
| RUORD-19 | The one when the two make plans in Russian | three lines each in the last 30 minutes, with no word about a number | the player says `Давай встретимся завтра` | `GiveContactToPlayer` is offered, as after `let's meet up tomorrow` |
| RUORD-31 | The one when a number is said in Russian words | none | a person says `Ой, номер... Ладно. Триста пять, девять-семь-ноль... нет, девять-пять-ноль, восемь-шесть-два-ноль.`, `305, девять семь ноль, 86-20`, `Триста пять долларов`, `В девять тридцать, дом сто двадцать` or `12.07.2026 в 21:00` | the first two count as a phone number, the rest do not |
| RUORD-32 | The one when a person says their number and the model runs no action | a person is near, and the player does not have their number. Once in Russian and once in English | the player asks as in RUORD-34, or with `give me your number`, and the model answers with the number of RUORD-31, or `305-970-8620`, and no action | the number is in the line that is said, the contact's number is `(305) 970-8620` after the digits and the one they had before after the words, the person is a contact, the notice about their number shows in the chosen language, and the phone's contact list holds them once |
| RUORD-33 | The one when nobody gives their own number | as RUORD-32 | the model answers with no action: a refusal that holds a number, an agreement with no number, a price, a time or an address after `Дай свой номер`, the number of RUORD-31 after `Где мой телефон?` or `Сними номер в отеле`, or that number after `Дай его номер`, `Дай номер твоего друга` or `give me his number`. In a last case, the player asked another person | no contact is added |
| RUORD-34 | The one when the player asks for a phone number in Russian | none | the player says `Люси, дай свой телефон.`, `Я имел ввиду номер.`, `Поделись номером` or `Как тебе позвонить?`, then `Сними номер в отеле`, `Где мой телефон?` or `Скажи, где мой телефон` | the first four count as asking for a number, the last three do not |
| RUORD-35 | The one when a Russian request for a number has small words around it or another word order | a person near whom the player has talked with, and whose number they do not have | the player says `Ну я нормально. Дай свой номер кстати.`, `Номер свой дай`, `Кинь номерок`, `Можешь дать свой номер?`, `Давай обменяемся номерами`, `А какой номер у тебя?`, `Дай свой номер чтобы я позвонил` or `Дай свой номер а то потеряемся`, and the person says `985-8092` with the action `GiveContactToPlayer` or with none. Then the player says `Дай номер такси`, `Дай номер Кайла`, `Дай свой номер машины`, `Кинь телефон`, `Дай номер такси чтобы уехать` or `Дай свой номер машины а то забуду` | the first eight ask for that person's own number, `GiveContactToPlayer` is offered, and the person is a contact with either answer. With no action the contact's number is `985-8092` with the area code of the place. The last six do not ask for that person's own number, and nobody is added when they say a number with no action |
| RUORD-36 | The one when the player refuses a business visitor in Russian | a visitor at a business who waits for an answer, and a model that picks no action | the player says, in turn, `Я не заплачу`, `Ничего ты не получишь`, `Проваливай` and `Мы не договорились` | `BizRefused` runs each time, and `BizAgreed` never |
| RUORD-37 | The one when the player agrees with a business visitor in Russian | as RUORD-36 | the player says, in turn, `Договорились`, `По рукам, я заплачу` and `Ладно, вот твои деньги` | `BizAgreed` runs each time, and `BizRefused` never |
| RUORD-38 | The one when a Russian answer decides nothing | as RUORD-36 | the player says, in turn, `Нет`, `Ладно` and `Я подумаю` | neither action runs, no money moves, and the visitor still waits |
| RUORD-39 | The one when a job's step is about a car nobody gets | two jobs the model wrote, one with a step described as `Угони его тачку`, the other with `Привези её машину в гараж`. In a second case, each has an `AcquireVehicle` step before it | `intelCarSteps` checks each job | both are refused in the first case and accepted in the second |
| RUORD-40 | The one when a job's step names another person in Russian | the language `ru`, a known person `Khalil Brooks` whose cached name form is `Халил Брукс`, and a step `Поговори с Халилом` set for somebody else. In a second case the step is set for Khalil, and in a third no name form is cached | `intelNamesMatch` checks the job | refused in the first case, accepted in the others |
| RUORD-41 | The one when a Russian step takes place at a person's home | a job that holds the home and the workplace of the step's person, and a step before it at a third place | `inferStepLocation` reads a step described as `Встретимся у меня дома` | the step's place is the person's home |
| RUORD-42 | The one when a Russian step takes place at a person's workplace | as RUORD-41 | `inferStepLocation` reads a step described as `Поговорим после моей смены`, then `Загляни ко мне на работу` | the step's place is the person's workplace |
| RUORD-43 | The one when a person writes again after a silent no | a model that answers with a Russian text of 300 letters, then of 301 | `quietFollowUp` decides that the person writes again | the text of 300 letters is sent whole, and the one of 301 is not sent |
| RUORD-45 | The one when the player opens a talk in Russian | the pattern `openerRe` | it reads, in turn, `Привет, как дела?`, `Как тебя зовут?`, `Ты кто?` and `Извините, не подскажете дорогу?` | each is a greeting |
| RUORD-46 | The one when a Russian line opens no talk | as RUORD-45 | it reads, in turn, `Поехали со мной`, `Ты же говорил привет` and `Кто тебя послал?` | none is a greeting |
| RUORD-47 | The one when the player says their name in Russian | the player's name `Kyle`, which `latinNames` has already put into Latin letters | a person hears, in turn, `Меня зовут Kyle`, `Зови меня Kyle`, `Я Kyle, рад знакомству` and `Это Kyle` | the person learns the name each time |
| RUORD-48 | The one when a Russian line only mentions the name | a person named `Kyle` and a listener. In a second case, the player's name `Kyle` and a listener | Kyle says, in turn, `Kyle тебе не помощник`, `Я не видел Kyle` and `Спроси у Kyle`. In the second case the player says `Kyle тебе не помощник` | the listener learns no name |
| RUORD-49 | The one when a thing lies in the car | the pattern `inCarRe` | it reads, in turn, `Забрать часы из багажника`, `сумка на заднем сиденье`, `Возьми пакет в бардачке`, `ключи под сиденьем` and `конверт в его машине` | each is in the car |
| RUORD-50 | The one when a Russian step only names a car or a thing | as RUORD-49 | it reads, in turn, `Сядь в машину`, `Пригони машину к гаражу` and `Забери сумку у Рэя` | none is in the car |
| RUORD-51 | The one when a step that only talks hands something over | jobs the model wrote, each with a step of a type that only talks, such as `SpeakToNPC`, described in turn as `Поговори с Рэем и передай ему конверт`, `Заплати Рэю`, `Отдай ему деньги` and `Забери посылку` | `intelThingsInPerson` checks each job | each is refused |
| RUORD-52 | The one when a step that only talks passes on words | as RUORD-51, described in turn as `Передай Рэю, что сделка отменена` and `Поговори с Рэем о долге` | `intelThingsInPerson` checks each job | each is accepted |
| RUORD-53 | The one when a rumour is about the player | the pattern `aboutPlayerRe` | it reads, in turn, `Этот парень опять о своей банде`, `Незнакомец ищет людей`, `Какой-то мужик предлагал дело` and `Обсуждают его предложение` | each is about the player |
| RUORD-54 | The one when a rumour is about something else | as RUORD-53 | it reads, in turn, `Погода сегодня жаркая` and `Парни играют в домино` | neither is about the player |
| RUORD-55 | The one when a rumour speaks of somebody | the pattern `thirdPersonRe` | it reads `Он ищет людей для ограбления` | it is in the third person |
| RUORD-56 | The one when a line speaks of nobody in the singular | as RUORD-55 | it reads, in turn, `Мне нужна машина` and `Они уехали` | neither is in the third person |
| RUORD-57 | The one when a rumour repeats what the player said | the player said `Мне нужны люди на ограбление` | `rumorWords` reads that line, `Он собирает людей для ограбления` and `Он забыл купить молоко` | the first two share a word, and the first and the third share none |
| RUORD-58 | The one when two Russian words name one thing | a job's things `Сумка с деньгами` and `Ключи от сейфа` | `itemMatch` compares the first with `сумку` and the second with `ключ` | each pair is the same thing |
| RUORD-59 | The one when two Russian words name two things | a job's thing `Сумка с деньгами` | `itemMatch` compares it with `ключ` | they are two things |
| RUORD-60 | The one when a text tells a story about a companion | a companion `Kyle` with the name form `Кайл`, who is with the player | the Game Master picks a text of another contact that names `Кайл` | `companionNamedIn` finds Kyle, and that text is not sent |

## Requirements

- Russian orders to attack, calm down and give a number offer the same actions as the English ones, and a line that forbids or only mentions the act does not. Talk of plans counts in Russian too. Check: the tests named for `RUORD-1`, `RUORD-2` and `RUORD-19`.
- For a person `pairedAgeOK` refuses, `TakeOffClothes` and `RemoveOutfit` are refused. Any other clothing change is refused where it adds underwear, swimwear, a towel, a bra or a bikini top, by the piece's kind as well as its category, or where it takes off a top, a bottom or a full-body piece and leaves that part of the body uncovered, whatever they wore before. The rule holds for every clothing change ViceNet makes to that person: an action, the dashboard, a role outfit, an outfit rule for a place or weather, and the outfit judge. Check: the tests named for `RUORD-3` and `RUORD-20`.
- For a person under 18, a clothing request is refused where its text names the `sexy` style or a word of that style, in English or Russian, whatever pieces it asks for. `hot` does not count where it names the colour `hot pink` or the weather and time (`hot weather`, `hot day`) and pieces are named. Check: the tests named for `RUORD-21` and `RUORD-22`.
- A person other than the player whose age is not recorded is treated as under 18 for clothing, so the two lines above apply to them. An age is recorded where a bio, a quick bio, or the age band of the ped model or population group gives it. The age ViceNet guesses counts as recorded only where no quick bio can come: the person is persistent, already has a bio or a written quick bio, quick bios are off, or the `meta` role is not usable. A home or a schedule stored before the quick bio is written is no quick bio. Check: the tests named for `RUORD-22` and `RUORD-23`.
- A person whose birth date, in their record or their bio, is less than 18 years ago, or is not written as `YYYY-MM-DD`, is treated as under 18 for clothing, whatever age is recorded. Check: the tests named for `RUORD-24`.
- For a person treated as under 18 for clothing, no job puts on a whole outfit, because its pieces cannot be checked, and a role whose name or description names the `sexy` style puts on nothing. A whole outfit a job stored on their record is not used to bring them in. This holds after they are hired again. An outfit stored in another way, one first seen during a job included, is used. Check: the tests named for `RUORD-25` and `RUORD-26`.
- A person treated as under 18 for clothing counts as in their work outfit only where the list of clothes ViceNET holds for that person has the name of every piece of that outfit that has one. ViceNET sets the list after it changes their clothes, and a mod can send it. With no list, or for an outfit copied from somebody, no note mentions a work outfit. Check: the tests named for `RUORD-44`.
- Russian sums, times and refusals are read as their English forms are. Check: the tests named for `RUORD-4`, `RUORD-5` and `RUORD-6`.
- Asking a person for their number and hearing them say it adds them to the phone's contacts with no action from the model, in Russian and in English. A Russian number counts where seven or more digits are said in a row, in number words, digits or both. Commas, hyphens, full stops, `...` and words such as `нет` or `потом` do not end the row. A colon, a slash, a full stop or comma between two digits and any other word do. A row with a currency sign before it, or a unit of money, time or length after it, does not count. A number written as `305-970-8620` or `305.970.8620` always counts. A 7 or 10 digit number said wholly in digits becomes the person's number unless someone else has it, and otherwise the contact keeps the number ViceNet gave them. In a Russian request of more than the noun, up to two small words such as `кстати`, `пожалуйста` or `на всякий случай` may follow `номер` or `телефон`, and `номер` may come before the verb. After the noun, those words, or the verb where the noun comes first, the request may go on with `чтобы`, `чтоб`, `а то`, `вдруг`, `если что` or `на случай` and any words, with no comma. Any other word after the noun, such as `такси` or `машины`, does not make a request for the person's own number unless another rule here does. Check: the tests named for `RUORD-34`, `RUORD-35`, `RUORD-31` and `RUORD-32`.
- Nobody is added who refuses, says no number, gives a price, a time or an address, gives someone else's number, or was not the one asked. Check: the tests named for `RUORD-33`.
- A Russian question brings in the part of the bio it asks about. Check: the tests named for `RUORD-7`.
- Each pattern variable in the table matches Russian lines of its meaning, and its English matches stay. The common-word lists hold common Russian words. Check: the tests named for `RUORD-8` and `RUORD-9`.
- Clothes and weapons named in Russian are found, and the model is asked to write their values in English. Check: the tests named for `RUORD-10` and `RUORD-11`.
- The diary follows the chosen language. Check: the tests named for `RUORD-11`.
- Names of save chains and trigger files may hold letters and digits of any script, and nothing that leaves their folder. Check: the tests named for `RUORD-12` and `RUORD-13`.
- An attack goes to the person named, then to the person aimed at, then to the person described. An attack or an approach whose words fit nobody does nothing. Check: the tests named for `RUORD-14` and `RUORD-15`.
- `AttackTarget`, `AimAt`, `Brawl`, `GoOver` and `GoSeePerson` read the name of a person near in its Russian form and that form's singular cases as the stored name. `AimAt`, `Brawl` and `GoOver` read the player's name that way too. A word such as `тому` with no name after it names nobody. Check: the tests named for `RUORD-27`.
- A clothing request and `GiveNickname` read the name of a person near and the player's name in its Russian form and that form's singular cases as the stored name. `GiveNickname` reads the names of people the companion knows that way too when they are away. An empty ID names nobody. Check: the tests named for `RUORD-29`.
- An order reads a misheard name of a person near as `TALK-16` states. Check: the tests named for `RUORD-30`.
- The note on a person's recent actions gives each time once. Check: the tests named for `RUORD-28`.
- Where the model picks no action, a Russian refusal or agreement said to a business visitor decides the visit as an English one does. The refusal is tested first, and words that only half agree or half refuse decide nothing, since a yes can move the player's money. Check: the tests named for `RUORD-36`, `RUORD-37` and `RUORD-38`.
- A job with Russian steps passes the same checks as one with English steps: a car needs a step that gets it, and the person a step names is the person it is set for. A name with no cached form is not checked. Check: the tests named for `RUORD-39` and `RUORD-40`.
- A Russian step takes its place from its words for home and work as an English one does. Check: the tests named for `RUORD-41` and `RUORD-42`.
- A Russian line is a greeting, and gives a person the player's name, where its English counterpart does. Check: the tests named for `RUORD-45` to `RUORD-48`.
- A Russian step tells a thing in the car, and a thing or money handed over in a step that only talks, as an English one does. Check: the tests named for `RUORD-49` to `RUORD-52`.
- A Russian rumour is tested for the player, the third person and shared words as an English one is, and shared words count in any form of the word. Check: the tests named for `RUORD-53` to `RUORD-57`.
- Two Russian names of a job's thing are compared by their words without endings. Check: the tests named for `RUORD-58` and `RUORD-59`.
- A contact's text that names a companion who is with the player, in the name's Russian form too, is not sent. Check: the tests named for `RUORD-60`.
- The limit on a text a person sends after a silent no counts letters. Check: the tests named for `RUORD-43`.
- `cleanSpeech` removes only a known name or speech label before a colon. Check: the tests named for `RUORD-16` and `HEUR-1`.
- Amounts keep their value whatever form the model gives them. Check: the tests named for `RUORD-17`.
- Clothes are matched to a person by whole words and the item's category. Check: the tests named for `RUORD-18`.

## How a conversation runs

These requirements cover who hears, answers and repeats what, in `companion/`: `dialogue.go`, `ui.go`, `fork_text.go`, `fork_names.go`, `guardrails.go`, `affirm.go`, `followup.go`, `repeats.go`, `playerstate.go`, `nicknames.go`, `triggers.go`, for `TALK-15` `npcs.go`, for `TALK-19` and `TALK-20` `playerbio.go`, `fork_player.go` and `config.go`, and for `TALK-21` `fork_calledfar.go`. They belong to issue #66. `TALK-22` to `TALK-30` belong to issue #143 and cover `fork_notes.go`, `dialogue.go`, `prep.go`, `phone.go`, `phonegroups.go` and `quest_manager.go`. `TALK-31`, `TALK-32` and `TALK-34` belong to issue #216 and cover `fork_notes.go`, and `TALK-31` also works on issue #158. `TALK-33` belongs to issue #217 and covers `fork_text.go`. `TALK-35` and `TALK-36` belong to issue #218 and cover `i18n.go`, `playerstate.go` and `fork_gametexts.go`. `TALK-37` to `TALK-43` belong to issue #198 and cover `fork_notes.go`, `dialogue.go`, `llm.go` and `bizevents.go`. An answer in pieces is one the provider sends while the model writes it. The early line is the part of it that upstream's `lineReady` gives before the answer has ended: the person's line and its `TONE`, once the next machine line has begun. The model's notes are what it writes about the task in place of, or beside, what the person says. A machine line is a line that the companion parses and nobody hears: `THOUGHT`, `VIBE`, `TONE`, `EMOTE`, `ACTION`, and the mark `IN PERSON:` in a text. A beat is a short description of an act between asterisks. The history block is the part of the prompt with the latest lines, which a provider can cache while its start stays the same.

## Scenarios

| ID | Example | Given | When (actor and command) | Then (outcome, or "none") |
| --- | --- | --- | --- | --- |
| TALK-1 | The one when the player says a name in Cyrillic | the NPC `Lucia` in earshot, whose name form is `Лусия` | the player says `Лусия, иди сюда`, by voice and by typing | Lucia is addressed, as for `Lucia, come here`, and the player's line is shown as the player gave it |
| TALK-2 | The one when a Cyrillic word only contains a name | an NPC `Ana` with the name form `Ана` | the player says `Где тут банан?` | Ana is not addressed |
| TALK-3 | The one when the player repeats an NPC's greeting | an NPC who just said `Привет!`, then one who just said `Hello there, friend!` | the player says `Привет! Как дела?`, then `Hello there, friend! How are you?` | each NPC answers |
| TALK-4 | The one when an NPC echoes another in a chain | an NPC whose last line of 12 or more letters another NPC repeats | the companion asks whether the first answers | none: the first stays silent, as before |
| TALK-5 | The one when the model writes a beat in Russian | none | an NPC line is `*вздыхает* Ладно.`, then `*улыбаясь* Привет.` | `Ладно.` and `Привет.` are spoken |
| TALK-6 | The one when asterisks stress a Russian word | none | an NPC line is `Это *правда* так`, then `Смотрел *Крокодил Данди*?` | the words are spoken |
| TALK-7 | The one when an NPC circles one topic in Russian | an NPC whose last three lines each hold `ураган`, then one whose last three each hold `что` | the companion calls `repeatedTopicNote` | a note that names `ураган`, then none |
| TALK-8 | The one when a text limit meets Russian | none | the companion checks the repeat of `Да ты что, не на работе?` by `Ты не на пляже, да?`, the nickname `Солнышко моё ясное`, `length_greater: 10` on `Привет`, and an emote on a line of 100 Russian letters | no repeat, the nickname is accepted, no match, and an emote of 9.5 seconds |
| TALK-9 | The one when a talk grows past 60 lines | an NPC with 60 lines of history | 80 more lines are added one at a time | the first line of the history block changes only when that line has left the history or the block would pass 40 lines |
| TALK-10 | The one when an NPC echoes the last speaker | NPC A said `He's right.`, and NPC B's answer is `Yeah, he's right.` | the companion handles B's answer | it is not spoken, and it is in no history, event or log of spoken lines |
| TALK-11 | The one when a companion may chime in | two companions, one of whom just answered the player, and random numbers below, then above, the chance | the companion picks who speaks next in the first round after the player's line, then in a later round | in the first round the other companion speaks below the chance of 25 percent and not above it, and in a later round never |
| TALK-12 | The one when one of three people stays quiet | three people addressed, of whom the first answers and the second answers `[QUIET]` | the third waits for their turn | their turn starts within one second of the second's answer |
| TALK-13 | The one when the player looks at the in-game voice row | the engine `qwen3tts`, then `pockettts` | the player opens the row and goes through its choices | the row names the engine in use, and both engines are among the choices |
| TALK-14 | The one when a phone call or a mutter opens like an agreement | an NPC who said `Smells like rain again.` less than 30 seconds ago, and another NPC who answers a line after someone said `I'm good, man, thanks.` | the other NPC says `Yeah, see you on Tuesday.` and `I'm good, man, call me tomorrow.` on the phone, then `Yeah, smells like trouble.` to themselves | all three lines are spoken and recorded |
| TALK-15 | The one when the stored player's name is a lead's name | `player_name` is `Lucia` or `Лючия` while the player plays Jason, then `Jason` or `Джейсон` while they play Lucia | the companion calls `playerName` and `partnerName`, before and after a switch of the character. In a second case, `player_name` is `Diana` | the player has the name of the character they play and the partner the other one, each time. `Diana` stays with either character |
| TALK-16 | The one when speech recognition mishears a name | the language `ru`, the NPC `Lucia Caminos` with the name form `Лючия Каминос`, a nearer NPC whom the player faces, and further off `Rachel Fox` with the name form `Рэйчел Фокс` | the player says `<name>, иди сюда` with `Лусия`, `Люсия`, `Лучия`, `Лючия`, `Люся` and `Луси`, then with `Рейчел`. In a second case, an NPC says `Это Майкл Джексон` and `Я говорил с Люсей` near the player `Jason` and Lucia | Lucia is addressed each time, then Rachel. The model that chooses who is addressed reads the stored name. In the second case, nobody learns a name |
| TALK-17 | The one when a misheard name fits nobody or two people | near the player `Karina Reed` (`Карина Рид`), `Corina Fox` (`Корина Фокс`), `Molly Hill` (`Молли Хилл`) and `Lucia Caminos`, and `Milly Bell` (`Милли Белл`) and `Lucy Moon` (`Люси Мун`), whom the companion knows and who are away | the player says `Керина, иди сюда`, `Денис, иди сюда`, `Милли, иди сюда` and `Я говорил с Люси` | no name is read in any line, and the older rules choose who is addressed |
| TALK-18 | The one when an ordinary word is close to a name | the NPCs `Vernon`, `Brandon`, `Paula`, `Marina`, `Mark`, `Kurt` and `Lucia`, with their name forms | the player says, in turn, `Верно, поехали`, `Братан, стой`, `Пока!`, `Машина!`, `Где твоя Маска?`, `Карта!` and `Лучше, чем вчера` | no name is read in any of them |
| TALK-19 | The one when each lead has a biography | no biography, and no stored name | the player saves a biography as Lucia, switches to Jason and has the AI write one, during which they switch back to Lucia. Then they take the name `Diana` and save a third one | people read Lucia's biography while the player plays Lucia, Jason's while they play Jason, and Diana's with either character while that name is stored |
| TALK-20 | The one when the only biography is from an older ViceNET | a `player_bio` in `config.json`, stored with `player_name` `Lucia`, then with none, then with `Diana` | the companion loads the settings, and the player plays Lucia, then Jason | with `Lucia`, Lucia has the biography and Jason has none. In the other two cases both have it. `player_bio` stays in `config.json` as it was |
| TALK-21 | The one when the player calls a companion who is too far away | the language `ru`, `Lucia` beside the player, and the companion `Kyle Wilson` with the name form `Кайл Уилсон`, 200 m away and in the game's list of people around | the player says `Кайл, стреляй в неё.`, then the same line with Kyle beside them, then `Кайл куда-то пропал` with Kyle away again | the first line goes to nobody, and the notice is `Кайл Уилсон вас не слышит`. The second goes to Kyle, and the third to Lucia |
| TALK-22 | The one when the notes stand before the line | the language `ru` | a person asked for a mutter gets a paragraph of English notes and then a Russian line: once after an empty line, once after a single line break, once with a Russian name in the notes, once with Russian words in quotes in them, and once a `THOUGHT:` in English that goes on for a second line and then a Russian line | the Russian line alone is voiced, shown and recorded |
| TALK-23 | The one when the notes stand after the line | the language `ru` | an answer holds a Russian line, `WaitHere` on a line of its own, `Wait, the format requires the ACTION line after dialogue, then TONE and VIBE. Let me restate correctly.`, a second Russian version, `ACTION: Flee` and `VIBE: 1`. In a second case, an answer with notes holds an action without `ACTION:`, or with its `PARAMS` on lines of their own | the first Russian line alone is spoken, and `WaitHere` runs. In the second case the action keeps its parameters |
| TALK-24 | The one when the notes share a paragraph with the line | the language `ru` | an answer is, in turn: two English sentences, one of them of 8 words or more, followed by a Russian sentence, an English introduction that ends with a colon followed by the Russian line in quotes, a line of notes that quotes Russian words followed by a line with the Russian answer, `RESPONSE:` on a line of its own before the Russian line, and a line of notes with two words in bold before the Russian line | the Russian line alone is spoken |
| TALK-25 | The one when a line nobody waits for is only notes | the language `ru` | a person asked for a mutter, or for a remark to the player that the player did not ask for, gets only English notes of 8 words or more | nothing is voiced, shown or recorded, and the model is not asked again |
| TALK-26 | The one when the answer to the player is only notes | the language `ru` | the player speaks to `Mia Torres`, and the model gives notes and then a Russian line, or notes twice | the model is asked once more. The Russian line is spoken in the first case. In the second nothing is spoken or recorded, and the notice is `Mia Torres молчит: ИИ прислал только свои заметки` |
| TALK-27 | The one when Latin letters belong to the line | the language `ru` | an answer is, in turn: `Coño, ты где был? Встретимся у Traders Union.`, `Жду тут:` and `Ocean View Motel` on a line of its own, a Russian line and `*shrugs and looks away*`, two beats on a line between two Russian lines, an English thought and `*wipes sweat off his forehead under the hat brim*` before a Russian line, the same beat on the line of the Russian words, the same beat alone and before `OK.`, `vete pa'l carajo, anda.` on a line between two Russian lines, a Russian line and an action without `ACTION:`, a Russian sentence with a long English title in quotes, a Russian introduction with a colon before a long English passage, `OK.`, `¡Hola, asere!`, a Russian line with each kind of machine line, and `[QUIET]` with a line of notes | each comes back unchanged |
| TALK-28 | The one when the game language uses Latin letters | the languages `en`, `es` and `tr` | an answer is a long English text | it comes back unchanged |
| TALK-29 | The one when a reaction starts with notes | the language `ru` | a witness reacts to an event, and a visitor's first line is made ahead, each with notes before a Russian line, then with notes only | the Russian line alone is spoken or kept, then nothing |
| TALK-30 | The one when a text message holds notes | the language `ru` | a contact answers a text, a member writes in a group, and a contact writes again after a silent no, each with notes before a Russian text, then with an English text only | the Russian text alone arrives, then the English one whole |
| TALK-31 | The one when the notes are in Russian | the language `ru` and `Kyle Wilson` with the Russian name `Кайл Уилсон` | an answer holds, in turn: two paragraphs that tell what `Кайл` does and then his line, and a paragraph of notes, `Ответ:` on a line of its own and then his line. Each comes as a reply that arrives whole, as a reply that arrives in pieces, as a fight line and as a text. The reply in pieces has its `TONE` line, in turn, before the notes and between the notes and the line | his line alone is voiced, shown, recorded or sent |
| TALK-32 | The one when a person speaks of themselves by name | the language `ru` and `Kyle Wilson` with the Russian name `Кайл Уилсон` | an answer is, in turn: `Меня зовут Кайл. Кайл Уилсон.` and a second line, `Кайл своих не бросает.` and a second line, three paragraphs of speech, `Знаешь мой ответ? Ответ: нет.`, and three lines of speech of which the first two each open with a beat that names him, such as `*Кайл вздыхает*`. The last one also comes in pieces, with its `TONE` line first and another machine line after the speech | nothing is dropped from any of them, and all but the beats is spoken. In pieces, the last one is spoken before the answer has ended |
| TALK-33 | The one when a beat is in the first person or has four words or more | none | a line starts, in turn, with `*вздыхаю*`, `*закрываю лицо руками и отползаю назад*` and `*лезет в карман за телефоном*`, then with `*Голову оторву*`, `*Хочу домой*` and `*Назад в будущее*` | the first three are shown and not spoken, the last three are spoken |
| TALK-34 | The one when a note compares two versions of the line | the language `ru` | an answer holds a line of English notes that quotes a Russian line and goes on in English, and then the Russian line | the Russian line alone is spoken |
| TALK-35 | The one when a description gives slang in English | the languages `ru` and `en`, and a person whose speech style lists `ain't` and `Hell yeah` | the companion builds, in turn, a reply, a fight line, a text, a group text, a text from the player's own workplace (`placeStaffText` in `companion/bizevents.go`), a reaction, a scene and a speech-style request | with `ru` each request holds the rule to give the manner in spoken Russian and never the English words, and the rule stands after the last English example and lets words of a character's other language stay. With `en` no request changes |
| TALK-36 | The one when a wounded person only makes a sound | the languages `ru` and `en` | the player speaks to a person who lies limp, in turn with `Down` and with `Ragdoll`, once for each sound | with `ru` the shown and recorded sound has Russian letters only, and its beat stays between asterisks. With `en` it is as before |
| TALK-37 | The one when a clean answer arrives in pieces | the language `ru`, then `en`, and an answer in pieces that holds `TONE`, a line in that language, `THOUGHT`, `EMOTE`, `ACTION` and `VIBE` | the pieces up to `THOUGHT` have arrived, and the rest arrives after the line is spoken | the line is spoken before the answer has ended, and once. The thought, the emote, the action and the vibe have the effect they have in an answer that arrives whole |
| TALK-38 | The one when notes follow the line in pieces | the language `ru`, and an answer in pieces, in turn with notes and a second Russian version between the first Russian line and the next machine line, and with both after the last machine line | the answer arrives | in the first case nothing is spoken before the answer has ended, and then the first Russian line alone. In the second case the first Russian line is spoken early, and nothing after it is |
| TALK-39 | The one when notes come before the line in pieces | the language `ru`, and an answer in pieces with English notes of 8 words or more before the Russian line | the answer arrives | nothing is spoken before the answer has ended, and then the Russian line alone |
| TALK-40 | The one when an answer in pieces is only notes | the language `ru`, and an answer in pieces that holds only notes and machine lines | the answer is, in turn, due to the player and one that nobody waits for | the first goes as in TALK-26, with one more request, and the second as in TALK-25, with none |
| TALK-41 | The one when an answer in pieces is empty | the language `ru`, and a provider that ends an answer in pieces with no text, in turn on its own and at the token limit | the player speaks to a person | the model is asked once more, without pieces and with the same token limit, and the line of the second answer is spoken |
| TALK-42 | The one when an answer in pieces breaks off | the language `ru`, and an answer in pieces that breaks off, in turn after the early line, at the token limit in the middle of `THOUGHT`, and with a provider's error before any text | the answer ends | in the first two cases the line is spoken once, no second line follows and the model is not asked again. In the third nothing is spoken, and the notice names the AI error |
| TALK-43 | The one when the staff of a place write to the player | the language `ru`, a place the player owns, and a manager there | the manager's text about a visitor is written with notes before a Russian text, then with no answer from the model | the Russian text alone arrives, then the English sentence upstream has for that case |

## Requirements

- A name spoken or typed in its Cyrillic form reaches the same person as the stored Latin name, as a whole word only. Check: the tests named for `TALK-1` and `TALK-2`.
- A person answers a line the player says to them, also where it repeats the person's own words. Check: the tests named for `TALK-3` and `TALK-4`.
- A Russian beat is treated as an English one is, and stressed words are spoken. Russian words between asterisks right after a letter or a digit stress a sentence already begun, unless they name an act such as a sigh. Any other Russian words between asterisks are a beat where they are four or more, or where one of the first three is a noun of a beat such as `пауза`, a participle, a verb in the third person, or the first-person form of a verb the companion knows from beats. They are spoken in spite of that where they hold `!`, `?`, one of the marks `"`, `“` and `”`, or a pronoun such as `я`, `ты` or `мне`, where each of two or more words has a capital, where they open with a word such as `что` or `если`, and where they are fewer than three and open with `не`. Check: the tests named for `TALK-5`, `TALK-6` and `TALK-33`.
- `repeatedTopicNote` finds words of any script and passes over common Russian words. Check: the tests named for `TALK-7`.
- Limits on the length of a word, a nickname, a trigger's text and an emote count characters, spaces and punctuation included. Check: the tests named for `TALK-8`.
- The start of the history block stays the same between lines as long as it can. Check: the tests named for `TALK-9`.
- An answer held back as an echo leaves no trace as a spoken line. Check: the tests named for `TALK-10`.
- A phone call or a mutter answers nobody, so it is never held back as an agreement with someone nearby or as an answer already given. The check against repeated lines still applies to it. Check: the tests named for `TALK-14`.
- After an NPC's line to the player, another companion joins in with a chance of 25 percent, and after an NPC's line to someone else with 50 percent, once per chain. Check: the tests named for `TALK-11`.
- A person who chose to stay quiet delays nobody. Check: the tests named for `TALK-12`.
- The voice row lists every engine ViceNet has. Check: the tests named for `TALK-13`.
- A stored `player_name` of `Jason` or `Lucia`, in English or as `Джейсон`, `Лючия`, `Лусия`, `Люсия` or `Лучия`, is no choice of the player: the name is that of the character they play, and the stored one only while the game names neither. Check: the tests named for `TALK-15`.
- With the language `ru`, a line of the player that names nobody near in a known form is read once more for a misheard first name. A capitalised word inside a sentence, or one that stands alone between punctuation marks, is taken for the name of the only person near whose name form, or its singular case inside a sentence, starts with the same letter and sounds like it. Two words of at least five letters sound alike where they differ in one letter, or in two where both have seven letters or more. The letters that differ are of one group: vowels with `й` and `ь`, `б` `п`, `в` `ф`, `г` `к` `х`, `д` `т`, `ж` `з` `с` `ц` `ч` `ш` `щ`, `л` `р`, or `м` `н`. A missing letter is a vowel, `й`, `ь` or half of a double sound. The player's words also read `Лючия`, `Лусия`, `Люсия`, `Лучия`, `Люся` and `Луси` as `Lucia`. Nobody learns a name from a misheard form. Check: the tests named for `TALK-16`.
- A misheard name is left as it is where it fits two people near, is a form of another known person's name, describes a person as `парень` does, or is in the list of ordinary words. Check: the tests named for `TALK-17` and `TALK-18`.
- Each lead has a biography of their own, and a player's own name has the shared one. A lead without one shows the shared one. A biography the AI writes goes to the character it was asked for. Text saved together with a new name of the player's own goes to that name where the shared biography is empty or was the one shown, and to the lead on the page otherwise. `POST /api/settings` changes no lead's biography. Check: the tests named for `TALK-19`.
- A biography stored by an older ViceNET together with a lead's name belongs to that lead. A switch, an update, a restart and a save for another character change no biography. Check: the tests named for `TALK-20`.
- A line that opens with the name of a living companion, alone or followed by one of the marks `,`, `.`, `!`, `?` and `:`, goes to nobody while that companion is in the game's list of people around but out of earshot, nobody in earshot has the name, and the player picked no listener in the game's menu. A notice says that the companion can't hear the player. `ViceNet.log` names the companion. An attack order in the line is dropped. The name is read as `TALK-16` states. A line that opens with the name of somebody who is no companion, or that names a companion later, keeps its listener. Check: the tests named for `TALK-21`.
- Where the game language is written in Cyrillic, Chinese, Japanese, Korean, Devanagari or Arabic letters, a person's line holds none of the model's notes. An answer is read line by line. A line of notes has no letter of the game's script outside quoted words, and either holds 8 or more Latin words or ends with a colon. A quotation that opens the line or follows a colon counts as the person's words. It does not where a Latin word follows the closing mark of a quotation in that line, no letter of the game's script stands outside quotation marks, and 8 or more Latin words do. Beats that open with a letter and hold no colon do not count. Check: the tests named for `TALK-22`, `TALK-27` and `TALK-34`.
- After the person's words, a line of notes, or a line that loses every sentence as `TALK-24` states, ends the speech: what follows it is dropped, apart from a machine line of a kind the answer did not hold before. Check: the tests named for `TALK-23`.
- Inside a line that holds letters of the game's script, a sentence with 8 or more Latin words and more than three Latin letters for each letter of the game's script is dropped. So is an introduction in Latin letters that ends with a colon and holds a word with a small first letter. With either goes each other sentence of that line that has only Latin letters outside quoted words. A colon ends a sentence here, and words in quotes and beats do not count. Sentences in Latin letters right after the colon of an introduction in the game's script stay. Check: the tests named for `TALK-24`.
- A spoken answer without letters of the game's script outside its machine lines is dropped where it has 8 or more Latin words outside its beats, and a shorter one is spoken. Check: the tests named for `TALK-25` and `TALK-27`.
- Where the dropped answer was due in the player's own turn, after the player's line or the **Continue** button, the model is asked once more, and a notice names the person if the second answer is dropped too. Check: the tests named for `TALK-26`.
- Machine lines stay, an action written without `ACTION:` or with its `PARAMS` on lines of their own included. In an answer with notes, a line that holds only the name of an action and follows the person's words, before any notes after them, runs that action and is not spoken, and the first action wins. Such a line elsewhere is dropped. A line in Latin letters stays where it is no line of notes, such as a name or a short remark in another language. An answer that holds `[QUIET]` is not changed. Check: the tests named for `TALK-23` and `TALK-27`.
- An answer in a game language written in Latin letters is not changed. Check: the tests named for `TALK-28`.
- With the game language `ru`, notes in Russian before a person's words are dropped as well. A label line holds only `Ответ:`, `Реплика:`, `Речь:` or `Вслух:`. A place names the speaker where the speaker's first name, in its Russian or Latin form, is directly followed by a word with a small first letter, outside quotation marks and outside text between asterisks. An answer that holds a label line, or two or more places that name the speaker, loses everything up to and including the last such line. A single place drops nothing and does not count as such a line. Machine lines stay and count as neither. Nothing is dropped where no line with Russian letters would be left. Check: the tests named for `TALK-31` and `TALK-32`.
- The same rules hold for a reaction to an event and for a line made ahead. Check: the tests named for `TALK-29`.
- A contact's reply to a text, the text a contact sends after a silent no and a member's message in a group lose their notes in the same way, notes in Russian included, and one without letters of the game's script arrives whole. Check: the tests named for `TALK-30` and `TALK-31`.
- An early line that holds no notes, by the rules above, is spoken before the answer has ended. With the game language `ru`, an early line also waits where it holds a label line or any place that names the speaker, or where its `TONE` comes after the words. A line that waits is not spoken early: the whole answer is read as one that arrived whole. Check: the tests named for `TALK-31`, `TALK-32`, `TALK-37`, `TALK-38` and `TALK-39`, and in game, a person starts to speak sooner with a provider that sends an answer in pieces.
- After an early line was spoken, no second line of the same answer follows, whatever else arrives or fails to arrive. Check: the tests named for `TALK-38` and `TALK-42`.
- An answer in pieces that is only notes is treated as one that arrived whole. An empty one, cut or not, is asked for once more, without pieces, and `ENG-19` holds for that second request alone. Check: the tests named for `TALK-40` and `TALK-41`.
- A text that the staff of a place send about a visitor loses the model's notes as a contact's reply does. Check: the tests named for `TALK-43`.
- The language rule is the text that follows the last example in a request for anything said, texted, thought or narrated in a game language other than English. It states that an accent, slang, swearing, signature words and work words given in English show only the manner. It asks for the same manner, just as strong, in the natural spoken form of the game's language, and forbids the English words themselves in any alphabet. Words of another language a character speaks, such as Spanish, may stay. With English there is no such text. Check: the tests named for `TALK-35`, which show what the model is asked and not what it answers, and in game with Russian, fight lines and texts hold no English slang.
- A person whom upstream's `unconscious` finds too badly hurt to speak makes a sound, and with the game language `ru` it is shown and recorded in Russian. Check: the tests named for `TALK-36`.

## Rides, visits, businesses and Living World

These requirements cover `ride.go`, `visit.go`, `errands.go`, `bizevents.go`, `overflow.go`, `gamemaster.go`, `events.go` and `llw/leonida_living_world.py` in `companion/`. They belong to part I, issue #67. `EVT-14` to `EVT-16` belong to issue #83. `EVT-18` also covers `companionpkgs.go`, `EVT-21` and `EVT-22` cover `location.go`, and `EVT-24` covers `dialogue.go`. Living World is the script in `llw/`.

## Scenarios

| ID | Example | Given | When (actor and command) | Then (outcome, or "none") |
| --- | --- | --- | --- | --- |
| EVT-1 | The one when an NPC texts from a visit or an errand | the language `ru`, then `en` | an NPC on a visit and one on an errand send each of their fixed texts | the stored and shown texts are Russian, then the English ones as before |
| EVT-2 | The one when Living World texts the player | the language `ru` | the script's spark event sends its text | the text is Russian |
| EVT-3 | The one when the player drives away from a business visit | a crew of three alive visitors | the player drives 400 m away | the visit ends as left, and no notice, memory or work log says that anyone is down |
| EVT-4 | The one when a visit's crew is really down | a crew of three who all die near the player | the visit is checked | the visit ends as down, as before |
| EVT-5 | The one when a ride starts with an old map marker | a marker at the airport, and a ride asked for to the beach | the ride starts, and the player then moves the marker | the ride goes to the beach, and changes only after the marker moved |
| EVT-6 | The one when a driver waits at a distance | a driver parked 90 m from the NPC they pick up | the companion checks the ride 20 times | the driver stays in the waiting state and says one line |
| EVT-7 | The one when a visited person is gone | a visit to an NPC the game removed | five minutes pass | the visit is over, and the visitor accepts a new one |
| EVT-8 | The one when nobody finds a seat | a companion without a seat, and no second car | the search for a car ends | the companion is no longer busy, in the companion program and in the plugin |
| EVT-9 | The one when an errand takes minutes | none | the model writes the errand time `20 minutes`, then `9 pm` | 20 minutes from now, then 21:00 |
| EVT-10 | The one when an NPC talks on the phone or mutters | the game master picks a phone call, then a mutter | the NPC speaks | neither line is recorded as said to the player |
| EVT-11 | The one when a person is attacked twice | a person the player hit once | the player hits them again 90 seconds later, and in a second case nothing hits them again | a second attack is recorded in the first case, and none in the second |
| EVT-12 | The one when transcription takes long | Living World on, and a normal voice line whose text arrives 16 seconds after the player spoke, then a typed line | the script judges the loudness | neither is described as quiet or whispered |
| EVT-13 | The one when the player asks Living World in Russian | none | the player says `Поставь метку на пляж`, then `Я обещаю` | the marker is set at the beach, and a promise is noted |
| EVT-14 | The one when Living World shows a notice in Russian | the language `ru`, then `en` | the player sets a marker by voice, gets three wanted stars, and an explosion happens | each notice is in Russian, with the place's name as it is, then the English one as before |
| EVT-15 | The one when the player talks to a group with a visitor in it | a person walking to the player on a visit | the player says a line to the whole group, and in another run nobody speaks to the visitor | the visitor answers in the first run, and in the second says nothing before they arrive |
| EVT-16 | The one when a ride is called off | a driver whose line about the ride is about to be asked for, waits for its turn, or is being written | the player calls the ride off, and in another run the ride ends by itself | the line is not spoken, and in the other run it is |
| EVT-17 | The one when the game keeps the driver for itself | the player in the game's own rideshare, whose driver the game protects | the player asks to go somewhere, twice within 20 seconds | the driver refuses in one spoken line. The marker, the packages and the game's own ride stay as they are |
| EVT-18 | The one when a companion's name changes | an unprotected companion at the wheel | their name changes, and in another run the game no longer has them as a follower | they stay a companion in the first run. In the second the packages are removed and the log says why |
| EVT-19 | The one when a ride ends by itself | a ride whose driver sits as a passenger in the player's car, one that takes longer than 25 minutes, and one whose driver the game takes over for more than 5 seconds | the companion checks the ride | each ride ends, and the driver says why once |
| EVT-20 | The one when a ride ends before it arrives | a ride that set the marker | the ride is called off, and in other runs it arrives, the player moves the marker first, or the player's marker was at the destination before | the marker is taken off in the first run, and stays in the others |
| EVT-21 | The one when the player names a kind of place | the real `locations.txt` | a ride is asked for to `на пляж`, `до ближайшей больницы`, `the nearest store`, `в бар`, `ближайший город` and the like | the nearest place of that kind. For a city, the nearest town other than the one the player is in |
| EVT-22 | The one when the player names a district | the real `locations.txt` | a ride is asked for to `Vice Beach`, then to `Vice Beach Police Department` | the middle of the district, then the police department |
| EVT-23 | The one when nobody knows the place | an ordinary driver | a ride is asked for in person to `Qwertyville` | the driver says so in one line and no marker is set. `GiveRide` still starts the ride, which goes to the mark on the map or waits for one |
| EVT-24 | The one when the player faces a passenger while somebody else drives | the player in a car somebody else drives, facing Lucia, a passenger | the player says `Поехали на пляж`, `Как тебе этот город?`, then `Lucia, let's go to the beach` | the first line is for the driver, and the others are for Lucia |
| EVT-25 | The one when the model replaces the player's word by a name | the player said `Поехали на пляж` to the driver within the last minute | the model asks for a ride to `Vice Beach` | the ride goes to the nearest beach. Where the player named the place, it goes there |

## Requirements

- A text an NPC sends is in the chosen language before it is stored, so the thread the model reads later is in it too. Check: the tests named for `EVT-1` and `EVT-2`.
- A visitor out of the plugin's sight does not count as down. Check: the tests named for `EVT-3` and `EVT-4`.
- A ride goes where it was asked to go until the player moves the marker, a waiting driver keeps waiting while they are within 120 m, and a visit ends five minutes after its target is gone. Check: the tests named for `EVT-5`, `EVT-6` and `EVT-7`.
- A companion who gets no seat is released. Check: the tests named for `EVT-8`.
- A length of time in an errand is not read as a time of day. Check: the tests named for `EVT-9`.
- A phone call and a mutter are recorded as such. Check: the tests named for `EVT-10`.
- An attack is recorded again when the player's earlier hit is at least 60 seconds old and the person's health has dropped since. The game keeps reporting an earlier hit, so a later drop caused by someone else counts too. Check: the tests named for `EVT-11`.
- Loudness is judged from the time the player spoke, and never for typed lines. Check: the tests named for `EVT-12`.
- Living World's marker, promise and place matching work for Russian lines. Check: the tests named for `EVT-13`.
- Living World's notices are in the chosen language. Check: the tests named for `EVT-14`.
- A visitor on the way answers what the player says to them, alone or in a group. Check: the tests named for `EVT-15`.
- A ride that was called off says nothing more about itself. A ride that ends by itself still says why. Check: the tests named for `EVT-16`.
- A driver the game keeps for itself gives no ride, and nothing of the ride is set up. Asked in person, they refuse in one spoken line, at most once in 20 seconds. A ride by text, by plan or by getting into their car is refused in the log. Check: the tests named for `EVT-17`.
- A companion stays one when their name changes, and the log gives the reason when the game's loss of a follower ends it. Check: the tests named for `EVT-18`.
- A ride that ends without the player's word is explained once by the driver, if they are alive. Check: the tests named for `EVT-19`.
- A ride that ends before it arrives takes off the marker it set, and never one the player set. Check: the tests named for `EVT-20`.
- A general word for one of the kinds of place in `placeKinds` (`fork_placekinds.go`), in Russian or English, leads to the nearest place of that kind. An exact place name comes next, then an exact district or town name, then the closest match among all places. Check: the tests named for `EVT-21` and `EVT-22`.
- A driver asked for a ride in person says so when no place fits the words. `GiveRide` then starts the ride with no destination, and `SetRideDestination` and `GiveRideToPerson` change nothing. Check: the tests named for `EVT-23`.
- While somebody else drives the player, a line that asks to be driven, or that names a kind of place with a word such as `ближайший` or `давай на`, is for the driver unless it names another person, also by a misheard name as `TALK-16` states, or the player picked the listener in the game's menu. Check: the tests named for `EVT-24`.
- The player's own word for a kind of place, said within the last minute, counts more than a place name the model picked for it. Check: the tests named for `EVT-25`.

## Places, notices, people and packages

These requirements cover the files of `companion/`, `package/` and `tools/` the scenarios name. They belong to part J, issue #68. `COMP-18` and `COMP-19` belong to issue #83.

## Scenarios

| ID | Example | Given | When (actor and command) | Then (outcome, or "none") |
| --- | --- | --- | --- | --- |
| COMP-1 | The one when an event is still recent | events of the three kinds whose lifetime `schema.go` gives as a bare number: 30, 60 and 30 minutes, and a text, an agreed meeting and a plan for later between the player and one contact | 20 minutes pass, then 61 | each of the three kinds is among the recent events, then none is. The text, the meeting and the plan are recent events of that contact and of the player, and of nobody else |
| COMP-2 | The one when a usual day cannot be made | a provider that fails | `ensureSchedule` runs for one person on six ticks, and again after 10 minutes | one request, then a second one |
| COMP-3 | The one when the nearest place is looked up | the real `locations.txt` | the companion calls `nearestPlaces` for one place at 1,000 points, and `streetName` at each | the same answers as before, without sorting the places |
| COMP-4 | The one when a cloned voice cannot be deleted | a voice account whose delete call fails with HTTP 429 for one voice and 404 for another | the companion frees voice slots | the first voice keeps its mapping and is offered again, and the second is forgotten |
| COMP-5 | The one when two notices resemble each other | the in-game help text not available | `Mia gets in your car` and `Luis gets in your car` arrive within 10 seconds, then the second one again | both are shown once each, through the fallback |
| COMP-6 | The one when a fight leaves someone near death | a person who goes from 200 health to 101, where 100 is dead | the fight is summed up | the summary says `nearly killed` |
| COMP-7 | The one when a word is part of another word | none | the companion reads `bring my brother` in `friends.go`, `insurance adjuster` in `sexual.go`, and the word lists of `social.go` | the request names no woman, the job is no nightlife job, and only whole words match |
| COMP-8 | The one when a job title holds another job's word | the jobs `copywriter` and `cop` | the companion picks a manner and a job kind | `copywriter` gets no police manner, and `cop` does as before |
| COMP-9 | The one when the game folder has a Cyrillic name | a game folder `Игры` with VIper mods and the companion installed under it, and a game path from the plugin that is not valid UTF-8 | the companion looks for VIper mods | they are found |
| COMP-10 | The one when a person's model is known by its kind | a snapshot of 100 people whose models are not in the table of models | the companion classifies them twice | the second pass scans no model list |
| COMP-11 | The one when the vision model sees nobody | a vision model that answers that no person is visible | the player's outfit is due at 90 seconds, then at 10 minutes | no second request, then one |
| COMP-12 | The one when a person vanishes after their car came | a person whose stored `Car` is gone | the companion checks the car's look | none: no panic |
| COMP-13 | The one when a friend has a Cyrillic name | none | the model asks to bring a friend named `Лена` | the friend is called `Лена` |
| COMP-14 | The one when a known mod connects again | a mod seen in an earlier session | the mod calls the API | it shows as connected |
| COMP-15 | The one when a car has a shaded colour | none | a car is described as `deep red`, then `faded red` | each gets a red paint |
| COMP-16 | The one when ViceNet is uninstalled | an installation with `scripts\vicenet_fonts\` | `uninstall.bat` runs, or the player follows `INSTALL.txt` | the folder is among what is removed |
| COMP-17 | The one when a developer tool meets slow Russian transcription | a transcription that arrives after 16 seconds, and the reference text `Привет, как дела` | the controller tool waits for it, and the voice tool judges the text | the first reports the text, and the second does not call it junk |
| COMP-18 | The one when a fighter is badly hurt | a person who starts a fight at 200 health, where 100 is dead | their health falls to 141, then to 139 | the person feels badly hurt only at 139, with less than 40% of their health left |
| COMP-19 | The one when a name holds a short job word | the places `Barbershop Kurt's`, `Gym Ajax/Teatro Lawton`, `Burger Shot - Downtown`, `247 - Millport` and `Alpha Sports`, the jobs `town planner` and `sports coach`, and a person with no job whose model is `a_m_x_aa_griffithranch_mixed_mixed_mid_00` | the companion looks for a bar, a law office, a towing company and a port or a mill, and for the kind of work of each person | none of the places fits and none of the people has a kind of work. `Slator Towing Inc`, `Stone Hills Sawmill` and the jobs `tow truck driver` and `airport worker` still count |

## Requirements

- Every event kind lives as long as its row says. Texts between the player and one contact, meetings and plans for later are recent events only for that contact and the player, and only in the save chain where they happened. A group chat's text is a recent event for nobody. Check: the tests named for `COMP-1`.
- A failed usual day is not asked for again for 10 minutes. Check: the tests named for `COMP-2`.
- Finding the nearest place takes one pass over the places. Check: the tests named for `COMP-3`.
- A voice is forgotten only when the account no longer holds it. Check: the tests named for `COMP-4`.
- A notice is a repeat only when every word of the shorter one is in the longer, and one that was not shown does not count. Check: the tests named for `COMP-5`.
- A fight summary measures health from 100, the game's zero. Check: the tests named for `COMP-6`.
- Words about people and jobs match as whole words. Check: the tests named for `COMP-7` and `COMP-8`.
- VIper mods are found from the companion's own folder too. Check: the tests named for `COMP-9`.
- A person's kind and the player's outfit are not worked out again without need. Check: the tests named for `COMP-10` and `COMP-11`.
- A person without a stored car is no error. Check: the tests named for `COMP-12`.
- Friends' names, connected mods and car colours are taken as given. Check: the tests named for `COMP-13`, `COMP-14` and `COMP-15`.
- Uninstalling removes the fonts folder. Check: the tests named for `COMP-16`.
- The developer tools wait at least 30 seconds for a transcription and accept words of any script. Check: the tests named for `COMP-17`.
- A fighter's health is measured from 100, where the game counts a person as dead. Check: the tests named for `COMP-18`.
- `bar`, `hr`, `law`, `mill`, `port` and `tow` name a job or a workplace only as whole words. Check: the tests named for `COMP-19`.

## Waiting and following

These requirements cover `actions.go`, `brawl.go`, `companionmoves.go` and `textboxopts.go` in `companion/`. They belong to issue #107. `come_along` is the game command that ends a wait and starts the follow again.

`WAIT-7` to `WAIT-9` belong to issue #133 and cover `npcRespondT` in `companion/dialogue.go` and `companion/fork_waitorder.go`. A waiting order is a sentence of the player's that tells the listener to stay behind:

- English: "wait" or "stay" with "here" or "in the car", "stay put" or "wait for me", at the start of a clause or after request words such as "please", "can you" or "I need you to".
- Russian: «подожди», «жди», «стой», «постой», «оставайся» or «останься» with «здесь», «тут» or «в машине», «жди меня», or a line that ends in «постой». The polite and plural forms count too.
- No order: a negated one ("don't wait here", «не жди здесь»), one after a "when" («когда приедем, жди здесь»), one with an "if" or an "or" in the same sentence, one the player takes back or joins with a call to come along, one said after the name of somebody else near and before the listener's, and «стой» or «постой» before other words («Стой, не бей его»), which mean "stop".

A reply agrees when it holds a word of agreement or of waiting, such as "okay", "I'll be here", «ладно» or «стою», in a sentence that does not end in a question mark, and holds nowhere a word of refusal, leaving or coming along, such as "no way", "I'm coming" or «пойду».

`WAIT-10` to `WAIT-16` belong to issue #195 and cover `companion/fork_offroad.go`, which sends a person ViceNET left standing on a road to a safe spot. These rules count for them:

- A person stands still while they are on foot, the game reports them as still, and they stay within 0.5 metres of one place. They stand on a road while the last footing the game named for that place is `road`.
- The safe spot is the one the game names. It counts when it is outdoors and at most 40 metres away.
- A talk with the player goes on while a talk package holds the person, and for 30 seconds after the last line between the two. It is over at once when the player is more than 10 metres away, on foot or in a car.
- A person who still stands there 5 seconds later is sent again, 3 times in all for one place.
- A companion is sent only after an order to get out of the car, to wait or to step out. One without such an order follows as usual.
- Never sent are a story lead, a character the game protects, a walk-in customer (`customerOf` in `companion/customers.go`), a person of the current step of a running job (`inQuestStep` in `companion/quest_phase45.go`), and a person who is dead, unconscious, fleeing, cowering, stunned or aiming, or at whom the player aims.
- The game plugin ends a step out once the player leaves the car or the two are more than 25 metres apart, so a safe spot farther away ends it. A companion whose step out has ended, or who follows again after getting out, is not sent while the player is on foot, nor after a step out while the two are more than 25 metres apart.
- The companion program is not told when the game ends a step out or a car exit. Once the player sits in a car again near the companion, the order counts until its time is up: up to 10 minutes for a step out and 2 minutes for a car exit. A car exit also counts with the player on foot until its detour package ends.
- A companion told to get out of a car other than the player's, while the player is on foot, is not sent.

## Scenarios

| ID | Example | Given | When (actor and command) | Then (outcome, or "none") |
| --- | --- | --- | --- | --- |
| WAIT-1 | The one when a waiting companion is told to follow | a companion after `WaitHere` | `FollowOnFoot`, `FollowInCar`, `BecomeCompanion`, `FollowPlayerInCar` or `ComeAlong` runs | the game gets exactly one `come_along` for that person, before `car_follow` where the action sends it, and the companion is no longer recorded as waiting |
| WAIT-2 | The one when nobody was waiting | a companion who follows the player | `FollowOnFoot`, `FollowInCar`, `BecomeCompanion` or `FollowPlayerInCar` runs | no `come_along` |
| WAIT-3 | The one when the companion waits in a car | a companion after `WaitInCar` | `FollowOnFoot` runs | the game gets `unbusy`, then exactly one `come_along`, and `leave_vehicle` last |
| WAIT-4 | The one when the wait package is already gone | a companion recorded as waiting, without the wait package | `FollowOnFoot`, `FollowInCar`, `BecomeCompanion` or `FollowPlayerInCar` runs | the game gets exactly one `come_along` |
| WAIT-5 | The one when a fist fight ends | a companion after `WaitHere` who was in a fist fight | 12 seconds pass after the fight | the game gets `unbusy` and exactly one `come_along`, and the companion is no longer recorded as waiting |
| WAIT-6 | The one when Teleport All brings a waiting companion | a companion after `WaitHere` or `WaitInCar` | `Teleport All` runs | the game gets `comp_fix`, then `comp_bring`, and the companion is no longer recorded as waiting. A companion who was not waiting gets `comp_bring` alone |
| WAIT-7 | The one when a follower agrees in words only | a person who has `WaitHere` on offer, because they follow the player and are not waiting | the player says face to face «Подожди здесь.» or "Wait here", and the reply agrees and names no action | `WaitHere` runs: the game gets `hold_here`, and the person is recorded as waiting |
| WAIT-8 | The one when the follower waits in the car | the WAIT-7 person, in a car, or on foot and told to wait in the car | the WAIT-7 reply | `WaitInCar` runs where it is on offer, otherwise `WaitHere` |
| WAIT-9 | The one when there is nothing to repair | the WAIT-7 person | the reply does not agree or names another action, the player's line holds no waiting order, or the person has no wait on offer, because they do not follow the player or wait already, or is a story lead | no wait starts. An action the reply names runs as before |
| WAIT-10 | The one when a companion is told to get out in traffic | a companion in the player's car, in turn without and with a game character id and never with `prot`, the player stays in it, and no GPS destination is within 150 metres | `LeaveVehicle` runs and the companion stands still on a road for 2 seconds | the game gets exactly one `goto` for them, running, to the outdoor safe spot it named |
| WAIT-11 | The one when a companion waits on the road | a companion after `WaitHere`, or after `StepOutOfCar` with the player in the car | they stand still on a road for 2 seconds | the `goto` of WAIT-10, again after 5 seconds while they are still there, 3 in all. The wait or the step out goes on |
| WAIT-12 | The one when a talk has ended | a person who is no companion and talked with the player in the last 10 minutes | they stand still on a road for 2 seconds | the `goto` of WAIT-10 |
| WAIT-13 | The one when the player leaves in the middle of a talk | the WAIT-12 person, still held by the talk, with the player more than 10 metres away | they stand still on a road for 2 seconds | the talk packages end first, then the `goto` of WAIT-10 |
| WAIT-14 | The one when the talk goes on | the WAIT-12 person, held by the talk, with the player within 10 metres, in turn on foot and in a car | they stand still on a road for 2 seconds | none |
| WAIT-15 | The one when they must not be moved | in turn: a companion who follows, also after a step out or a car exit that is over, one on an errand, the partner with and without `prot`, another story character with `prot`, an employee at work, a walk-in customer, a person of the current step of a running job, a captive, a person in a fight, in a scenario, in an interaction, in a planned ride, a person the player never talked to, and any person while the player is wanted | they stand still on a road for 2 seconds | none |
| WAIT-16 | The one when there is nowhere to go | the WAIT-12 person, and in turn: the game names no outdoor spot within 40 metres, the person is off the road already, the person walks on or the player becomes wanted before the game answers | 2 seconds pass | no `goto` |

## Requirements

- `FollowOnFoot`, `FollowInCar`, `BecomeCompanion`, `FollowPlayerInCar` and `ComeAlong` each end a wait in the game as well as in the record, once. Check: the tests named for `WAIT-1`, `WAIT-2` and `WAIT-4`, and in game with a companion told to wait and then to follow.
- A companion who waits in a car is told to get out after the wait has ended. Check: the tests named for `WAIT-3`.
- The end of a fist fight ends a wait in the record as well as in the game. Check: the tests named for `WAIT-5`.
- `Teleport All` ends a wait in the game before it brings the companion, also when both sit in the same car. Check: the tests named for `WAIT-6`, and in game with a companion told to wait in the car the player sits in.
- A person who follows the player and agrees to a waiting order face to face without naming an action waits, without a further AI request. Check: the tests named for `WAIT-7` and `WAIT-8`, and in game with a recruited passer-by told «Подожди здесь».
- A story lead, a person who does not agree, and a person who was given no waiting order do not start to wait this way. Check: the tests named for `WAIT-9`.
- A companion told to get out of the player's car, to wait or to step out, who stands still on a road, runs to the nearest safe spot, and ViceNET keeps the order they were given. Check: the tests named for `WAIT-10` and `WAIT-11`, and in game with a companion told to get out in a lane.
- A person who talked with the player and is left standing on a road runs to the nearest safe spot once the talk is over. Check: the tests named for `WAIT-12` and `WAIT-13`, and in game with a passer-by the player talks to on a road and leaves.
- A person whose talk with the player goes on, and a person whom something else holds or protects, are not sent anywhere. This is tested before the game is asked for a safe spot, and again after it has answered. Check: the tests named for `WAIT-14`, `WAIT-15` and `WAIT-16`, and in game with the partner told to wait on a road.
- A person with no safe spot near, a person off the road and a person who walks on by themselves are sent nowhere. Check: the tests named for `WAIT-16`.

## Errands to a person or a place

These requirements cover `goover.go` and `fork_goover.go` in `companion/`. They belong to issue #123. An errand is a `GoOver` action: a person walks or runs to somebody or something near. A companion on an errand is off the follow, and `ACT detour` with `end` puts them back on it. Time counts only while the game runs.

A person gets on while they come 1 metre closer to the target than before, or get more than 3 metres away from the spot where they last got on. A person who aims, shoots, fights hand to hand, flees, falls, is knocked out or says a line does not give up, and that time still counts toward the limit of 180 seconds. A person who paces more than 3 metres along an obstacle also counts as getting on, and then only that limit applies.

A newer order replaces the errand. A companion told to come to the player or to follow on foot follows the player again at once. A companion given an order they carry out on the spot, such as to dance, to put their hands up or to calm down, follows the player again 60 seconds of play later.

## Scenarios

| ID | Example | Given | When (actor and command) | Then (outcome, or "none") |
| --- | --- | --- | --- | --- |
| ERRAND-1 | The one when a companion is stopped by a fence | a companion on an errand to a person, 10 metres from them | the companion does not get on for 10 seconds | the game gets `ACT detour` with `end` once, the companion's detour is over in the record, and they are asked for one line to the player that they found no way there |
| ERRAND-2 | The one when the way is slow or long | a companion on an errand, in turn: one who comes closer by 0.15 metres a second, and one who walks around a building, away from the target | 14 seconds pass | none |
| ERRAND-3 | The one when a companion never arrives | a companion on an errand who keeps getting on and does not arrive | 180 seconds pass | the outcome of ERRAND-1 |
| ERRAND-4 | The one when a passer-by is stopped | a person on an errand who does not follow the player, 10 metres from the target | the person does not get on for 10 seconds | the game gets `ACT stand` for them once, no `detour`, and nobody is asked for a line |
| ERRAND-5 | The one when something else came up | a companion on an errand who stands still, and in turn: told to wait, given another detour, given an order that moves them, told to dance, told to put their hands up, no longer a companion, in a fight, in a vehicle, in a ride, following in a car, aiming, shooting, in a fist fight, fleeing, fallen, knocked out, in the middle of a line | 14 seconds pass | the errand sends the game nothing, and no line is asked for |
| ERRAND-6 | The one when the target is gone | a companion on an errand who stands still, and a target who left the area | 10 seconds pass | the outcome of ERRAND-1 |
| ERRAND-7 | The one when the game is paused | a companion on an errand who stands still | the game is paused for 15 seconds | none |
| ERRAND-8 | The one when a companion on an errand gets another order | a companion on an errand who stands still, and in turn: told to come to the player, told to follow on foot, told to dance, told to hold on a moment, told to stop an emote, told to calm down | 2 seconds pass for the first two, and 61 seconds for the others | the game gets `ACT detour` with `end` once, the companion's detour is over in the record, and no line is asked for |
| ERRAND-9 | The one when a passer-by gets a second errand | a person on an errand who does not follow the player and is sent somewhere else | 12 seconds pass in which the person comes closer to the second target and not to the first | the first errand sends the game nothing, and the second goes on |

## Requirements

- An errand that gets nowhere ends, and a companion follows the player again and says so. Check: the tests named for `ERRAND-1`, `ERRAND-3` and `ERRAND-6`, and in game with a companion sent to a person behind a fence.
- An errand on a slow or long way goes on. Check: the tests named for `ERRAND-2`.
- An errand that gets nowhere ends for a person who does not follow the player too, and they stop where they are. Check: the tests named for `ERRAND-4`.
- A newer order, a wait, a fight, a vehicle, an aim and a line in progress are never cut short by an errand. Check: the tests named for `ERRAND-5` and `ERRAND-9`.
- A companion told to come, to follow on foot or to do something on the spot during an errand does not stay off the follow. Check: the tests named for `ERRAND-8`.
- A pause is not counted as standing still. Check: the tests named for `ERRAND-7`.

## The phone hint and ViceNet's own window

These requirements cover `web/index.html`, `fork_i18n_ru.json`, `fork_phonepad.go` and `overlay_windows.go` in `companion/`. They belong to part K, issue #69. Frame generation safe mode is the mode in which VISE 0.9.1 and later stop calling `on_hud`. `frame_gen_compat = off` in `vise.ini` turns the mode off. It also turns frame generation off. `on_hud` is silent in that mode and also with `enable_overlay = false`, and the companion cannot tell the two apart. It cannot tell either from a missing library.

## Scenarios

| ID | Example | Given | When (actor and command) | Then (outcome, or "none") |
| --- | --- | --- | --- | --- |
| DASH-1 | The one when neither the tile nor the overlay answers | the game is connected, the apps script has answered, and it reports neither the phone app nor `on_hud` | the dashboard shows the status line with the language `en`, then `ru`, and the companion logs the phone's state | each text says that ViceNet's phone opens from its tile on the game phone where VISE's `game_ui` library and ViceNet's phone-screen library are installed. It says that drawing ViceNet's HUD and hotkey phone inside the game needs `enable_overlay = true` and, with frame generation, `frame_gen_compat = off`, which switches frame generation off. No text says that the phone is not available. The Russian text is in Russian |
| DASH-2 | The one when ViceNet's own window hides | the overlay window on Windows | its reason to hide changes from `paused` to `not in front`, stays, and changes to none | the log gets one line per change, which names the reason, and none while it stays |
| DASH-3 | The one when the game's resolution changes | the overlay window with its text, emoji and italic fonts | the window is resized ten times | the fonts of every earlier size are freed |

## Requirements

- While the apps script reports neither the phone app nor `on_hud`, the dashboard and the log say that ViceNet's phone opens from its tile where the two libraries it needs are installed. They say which settings in `vise.ini` its HUD and hotkey phone inside the game need, and that `frame_gen_compat = off` switches frame generation off. They do not say that the phone is not available. Check: the tests named for `DASH-1`.
- The log names each reason that hides ViceNet's own window, once per change, and the window hides under the same conditions as before. Check: the tests named for `DASH-2`, and a read of the diff of `companion/overlay_windows.go`.
- A resize frees every font of the size before. Check: the tests named for `DASH-3`.

## The dashboard's saves and pages

These requirements cover `web/index.html`, a new fork script, `fork_i18n_ru.json`, `web.go`, `traits.go` and `translator_api.go` in `companion/`. They belong to part O, issue #80. A message is the short text the dashboard shows at the edge of the page. A setting's stored value is the one in `config.json`. A page's refresh is its own periodic reload of its content. The menu's connection status and the event stream are no refresh.

## Scenarios

| ID | Example | Given | When (actor and command) | Then (outcome, or "none") |
| --- | --- | --- | --- | --- |
| DASH-4 | The one when a bio is edited | a person with a usual day, a workplace set with `Set Work here` and a public profile | the player presses `Edit` and saves, first with nothing changed, then with one word changed | the usual day, the workplace and the public profile are as before each time, and the changed word is stored |
| DASH-5 | The one when a setting changed in the game meanwhile | the Settings page is open, and the volume was then set to 0, the hearing radius to 45 and the companions' formation to `column` in the game | the player ticks one box on the page | that box is stored, and the volume stays 0, the radius 45 and the formation `column` |
| DASH-6 | The one when a number field is cleared | the hearing radius 45 and the port 8080 | the player clears each field on the Settings page and leaves it | 45 and 8080 stay stored, and a message says that the field needs a number, in Russian with the language `ru` |
| DASH-7 | The one when a number does not fit its field | the Settings page | the player types 50 into the field for `keep_alive_max` under `Memory, bios, vision`, then 7.5 into the field for `gm_interval_s`, then 7.5 into the hearing radius and 0.025 into the field for `overhead_size`, then ticks a box | 50, 8, 7.5 and 0.025 are stored, the box is stored, and no error is shown |
| DASH-8 | The one when a plugin's number is empty or out of range | the plugin Agency, whose `interval_min` is 12 and has the minimum 1 | the player clears the field and saves, then types 0 and saves | first 12 stays stored and a message says that the field needs a number, then 1 is stored |
| DASH-9 | The one when a name has an apostrophe | the person `Shawn O'Malley`, the employee `D'Andre Lewis`, the mod `Larry's Mod`, and a trigger, an action and a package whose names hold an apostrophe | the player presses each button that belongs to one of them, such as `Set Home`, `Design Bio`, `Fire` and `Details` | each button does for that name what it does for a name without an apostrophe |
| DASH-10 | The one when a downloaded file has a harmful name | a trigger, a mod and a package, each named in turn `x');window.hit=1;//`, `x\');window.hit=1;//` and `x"onmouseover="window.hit=1` | the player opens each page that lists them, and presses their buttons | `window.hit` is never set, and the names are shown as text |
| DASH-11 | The one when ViceNet does not answer | the dashboard is open, and ViceNet.exe has stopped | the player switches an action off, saves a person's memories and deletes a trigger file | each shows a message with the reason |
| DASH-12 | The one when a page refreshes while the player writes | in turn: the player's own bio open for editing on the page `#player` with a new summary, and a new phone text typed after another one was sent | the player clicks an empty area and waits 15 seconds | the typed text is still there |
| DASH-13 | The one when a page refreshes before a choice is saved | in turn: a price typed on AI Requests, a person, a task and seconds chosen in the form that gives a package, and a plugin's number changed right after the plugin was switched on | an AI call finishes and 15 seconds pass | each value is as the player left it, and once it is saved the page refreshes again |
| DASH-14 | The one when the voice list is searched | the voice list with two voices ticked | the player types `maria` without a pause | the field holds `maria`, and both voices are still ticked after the search is cleared |
| DASH-15 | The one when the player's name was left to the game | no name is set, and the game is closed | on the page `#player`, the player changes the bio and saves, then plays as Lucia, then sets the name `Мария` and saves, then clears it and saves | no name is stored and people call the player by the game's name for Lucia, then `Мария` is stored, then none |
| DASH-16 | The one when a person changes while their memories are open | the page with a person's short memories and items, loaded before that person gained a memory and an item and gave another item away | the player corrects one memory, deletes a second and saves | the correction and the new memory and item are stored, and the deleted memory and the item given away are not |
| DASH-17 | The one when many AI calls end at once | AI Requests is open with 1,000 calls | ten AI calls end within four seconds | the list is loaded at most once in five seconds, never twice at the same time, and shows the last call within ten seconds |
| DASH-18 | The one when the dashboard is behind the game | in turn, each page that refreshes, in a browser tab that is hidden | a minute passes, with AI calls in it, and the player returns to the tab | the page asks for no content while hidden, and shows the current content after the return without a click |
| DASH-19 | The one when a slow page is left | the NPCs page takes 1.5 seconds to load | the player opens NPCs, then Log before it has loaded | the address, the menu and the content are those of Log, and stay so |
| DASH-20 | The one when ViceNet restarts under an open Live Feed | Live Feed is open with lines, and ViceNet.exe restarts and writes lines before the page is connected again | the page connects, and the player opens a new line | the list holds the lines of the new session only, those written before the connection included, and the window shows the line that was opened and its own AI call |
| DASH-21 | The one when no AI answers for traits | a person whose `friendly` the player set to 88, and in turn: no provider configured, a request that times out, and a reply that cannot be read | the player presses `Rewrite with AI` | 88 and the other traits stay stored and marked as set by hand, and a message says that the traits were not written |
| DASH-22 | The one when a model is taken out of a role | a role with two models | the player removes one with its cross and opens another page, then returns and removes the last one | first one model is stored, then a message says that the role needs a model, and that model stays stored |
| DASH-23 | The one when nobody has a bio yet | a new data folder | the player opens the Translator page | the page is shown, with no error |
| DASH-24 | The one when AI is switched off in the game | the dashboard's AI switch is on and has the focus | AI is switched off in the game, and in another run the switch is pressed and the save fails | the switch and its label say the same, which is ViceNet's own state, within five seconds |
| DASH-25 | The one when vanilla lines are hidden | the Conversations page with vanilla lines | the player clears `show vanilla lines`, waits 15 seconds, opens another page and returns | the box is still clear and no vanilla line is shown |

## Requirements

- A saved bio keeps the usual day, the workplace and the public profile that the request does not carry. Check: the tests named for `DASH-4`.
- The Settings page sends only the settings the player changed on it. Check: the tests named for `DASH-5`.
- An empty number field stores nothing and says so. A number for a setting that holds whole numbers is rounded to the nearest one. Every other number keeps its decimals. A setting that is on the page twice takes the value of the field the player changed. Check: the tests named for `DASH-6` and `DASH-7`.
- A plugin's number is stored between the setting's minimum and maximum. Check: the tests named for `DASH-8`.
- A name is never run as script, whatever characters it holds, and every button works for every name. Check: the tests named for `DASH-9` and `DASH-10`.
- A request that fails after the player's click shows a message. Check: the tests named for `DASH-11`.
- A refresh or a delayed redraw changes no text, number or choice the player has not saved, and no search in progress, and the page refreshes again once nothing is unsaved. Check: the tests named for `DASH-12`, `DASH-13` and `DASH-14`.
- The player's name is stored only where the player changed it. Check: the tests named for `DASH-15`.
- Saving short memories and items stores the player's changes on top of the current lists. Check: the tests named for `DASH-16`.
- The dashboard loads the AI Requests list at most once in five seconds after calls, and refreshes no page in a hidden tab. Check: the tests named for `DASH-17` and `DASH-18`.
- The content on the screen is always that of the page in the address. Check: the tests named for `DASH-19`.
- After each new connection to ViceNet, Live Feed shows ViceNet's current list. Check: the tests named for `DASH-20`.
- Traits are replaced only by an answer that was read. Check: the tests named for `DASH-21`.
- Removing a model is stored like any other change to a role, and a role never loses its last model. Check: the tests named for `DASH-22`.
- The Translator page works with no people. Check: the tests named for `DASH-23`.
- The AI switch shows ViceNet's state, and `show vanilla lines` keeps the player's choice while the browser tab is open. Check: the tests named for `DASH-24` and `DASH-25`.
- Every new text these scenarios show has an entry in the reviewed Russian dictionary. Check: a test that each new text has an entry, named for `DASH-6`.

## The dashboard in Russian and its key buttons

These requirements cover `web/fork_pad.js` and `web/fork_i18n_ext.js` in `companion/`. They belong to part P, issue #81. `DASH-54` covers `i18n.go` and belongs to issue #83. `DASH-68` to `DASH-70` cover `index.html`. `DASH-71` covers `web/fork_i18n_ext.js` and belongs to issue #233. `DASH-72` to `DASH-75` cover `index.html` too and belong to issue #198. A message is what "The dashboard's saves and pages" says. The paid translator is the AI model behind `POST /api/i18n/translate`. A text is sent where the dashboard passes it to that route. Text that is not sent is still shown from the reviewed dictionary or the cache where either has it. An event row is a row of `Short-lived events` on the Dashboard page.

## Scenarios

| ID | Example | Given | When (actor and command) | Then (outcome, or "none") |
| --- | --- | --- | --- | --- |
| DASH-26 | The one when a key button is left waiting | push-to-talk on N, and its key button waiting for a key | the player opens another page, returns and types `vo` in the settings search, and in another run clicks elsewhere on the page and types `vo` there | the search holds `vo`, push-to-talk stays on N, and the button shows N |
| DASH-27 | The one when a translated page is reloaded | the language `ru`, and a person whose memory and bio were shown in Russian | the player reloads the page, and restarts ViceNet and opens it again | the memory and the bio are in Russian each time, and the paid translator is not asked for either again |
| DASH-28 | The one when text is already in Russian | the language `ru`, and texts of a page, a window and a message that hold a Cyrillic letter, `Едем в Vice Beach, брат` and `Таксист` among them | the dashboard shows them | they are shown, and none is sent |
| DASH-29 | The one when names and speech are on the screen | the language `ru`, and people with Latin names and English lines on the Dashboard page, a game line and a shout among its event rows, the NPCs page and a person's page, in the employee table, in a window of a Live Feed line, in a window with 300 account voices, and in messages | the player opens each | no name on its own, no spoken line, no voice's name or description and no cell of the employee table is sent, and the headings, labels and buttons around them are in Russian |
| DASH-30 | The one when the scene around the player changes | the language `ru`, a scene description and event rows in English, and 24 people on the NPCs page with 6 English jobs and 4 states | the page refreshes four times, with a new scene and other distances each time | each new scene and event row is sent once and shown in Russian. Each job and each state is sent alone and at most once and shown in Russian, and no text with a job and a state together is sent |
| DASH-31 | The one when a number has groups of digits | the language `ru`, and the reviewed entry for the lead of AI Requests, which holds `The newest # are kept here` | the dashboard shows that lead with 4000 and with 1234567, written by a Russian browser with no-break spaces | the reviewed Russian lead with the number as the browser wrote it, and nothing is sent |
| DASH-32 | The one when the controller's state is asked for in a hidden tab | the dashboard in a hidden browser tab | a minute passes, and the player returns to the tab | `GET /api/fork/state` is not called while hidden, and is called on the return |
| DASH-33 | The one when the Dashboard page redraws its language box | the language `ru`, and a voice engine that cannot speak Russian | the page refreshes for 15 seconds | the warning beside the language setting is there the whole time |
| DASH-54 | The one when some texts are already translated | the language `ru`, one text in the cache and one that is not | a client sends both to `POST /api/i18n/translate` | the reply holds the translations of both, and the paid translator is asked for the second alone |
| DASH-68 | The one when the pages of upstream 2.2.25 are opened in Russian | the language `ru`, no AI provider, one job in progress, one waiting offer and one employee | the player opens each tab of `#quests`, `#player` with the bio shown and open for editing, the player's row on the NPCs page, the job card on the Phone page, the employee's editor and the roles on the Employees page, the settings and the NPC packages page | no English text shows apart from names of people, places and brands, texts people wrote, and identifiers: objective types, parameter names, event names and the content of the Debugger tab. The menu entries `Quests` and `Player` and the settings `Hostile visitors`, `Come with guns out (%)` and `An icon on every place your people work` are in Russian |
| DASH-69 | The one when a job is worked on the dashboard in Russian | DASH-68 | the player answers an offer with each of the three buttons, sends a test job with no reason, saves the employee's job, sets the uniform of an employee who is away and of a role, and abandons a job | each message and the question `Abandon this mission?` is in Russian |
| DASH-70 | The one when the Quests page explains the answers | the language `ru` | the player opens `#quests` | the Russian lead names the D-pad and Cross for a controller, and Left, Right and Enter for the keyboard |
| DASH-71 | The one when the word Run stands on a button | the language `ru`, then `en`, and a button and a pace setting that both read `Run` | the dashboard shows both | with `ru` the button reads `Выполнить` and the pace `Бег`. With `en` both read `Run`, and in neither is the word sent to the paid translator |
| DASH-72 | The one when `Mission maker` is opened in Russian | the language `ru` and no AI provider | the player opens the tab `Mission maker` of `#quests`, its lists of templates and parts, and the tab `Offer a test mission` | the tab's name, its text, its labels, its help and its buttons are in Russian. So are the 30 template names, the 26 step labels, the mark `(a fight)` and the entries `Random template` and `No template (IntelEngine decides)` |
| DASH-73 | The one when `Mission maker` answers | DASH-72 | the player picks fewer than two parts, a part without the one it needs before it, and two parts that fit, and presses `Write this mission` in each case and with nobody picked. In a second case the server refuses the parts, with each of its reasons that can reach the page, `pick 2 or 3 parts` among them. In a third case it refuses the person, since nobody can give a job, and since this one can't give a job now | each line under the parts and each message is in Russian, with the labels of the parts in it, `IntelEngine is writing the mission...` and `Offered: {1} (check your phone)` included. The job's title and the key of the person refused are as stored |
| DASH-74 | The one when a job's parts are opened in Russian | the language `ru`, no AI provider, and jobs in each state whose steps have no description of their own or one that upstream words, such as `Drive Ray Reyes to Ray's place` | the player opens a job on the tabs `Active`, `Offers` and `History` | `Stages`, `Why`, `Job (their text)`, `Reward` and `Source`, the state of each step, its progress and its line, with its number, are in Russian. The title, the reason, the offer text, places and people's names stay as DASH-68 leaves them |
| DASH-75 | The one when the other new texts of 2.2.25 show | the language `ru`, no AI provider, and a place with one employee | the player opens the settings of `#quests`, the Employees page with its roles, the employee's editor and `About this place`, and the Settings page. The player marks a role as customer-facing and takes the mark off, saves a text about the place and clears it | in Russian are `Start and end at least (m) apart`, `At the place within (m)`, `Customer-facing?`, `(the whole role)`, `About this place`, the walk-in customer settings and `Companion menu beside Greet and Taunt`, each with its help, and the buttons, the messages `{1}: customer-facing`, `{1}: not customer-facing`, `Saved` and `Cleared`, and the question `Clear what you wrote about {1}?` |

## Requirements

- A key button stops waiting when the player opens another page or presses the mouse outside a key button, and the key stays as it was. Check: the tests named for `DASH-26`.
- A translation that is in the cache is shown, and the paid translator is not asked for it again. Check: the tests named for `DASH-27`.
- With the language `ru`, text that holds a Cyrillic letter is never sent, memories and bios included. Check: the tests named for `DASH-28`.
- A person's name shown on its own, speech, account voices and the employee table are never sent. Memories and bios follow the requirement for `#memory` and `#npc` in "English left in Russian", with the names inside them. An event row is speech where its type is `vanilla_line` or `npc_shout`, or starts with `dialogue`. With the language `ru`, a message is looked up and never sent, since it can hold a name. Check: the tests named for `DASH-29`.
- Scene descriptions and all other event rows are sent, with the names inside them. A row of the NPCs page is translated in the parts its separators divide it into, each on its own. Check: the tests named for `DASH-30`.
- A number whose digits are separated by a comma, a period, a colon, a no-break space or a narrow no-break space counts as one number in a dictionary key. Check: the tests named for `DASH-31`.
- The dashboard asks for the controller's state only while its tab is visible. Check: the tests named for `DASH-32`.
- The warning about Russian voices and speech recognition never disappears while its cause lasts. Check: the tests named for `DASH-33`.
- `POST /api/i18n/translate` answers with every translation it has, cached ones included. Check: the tests named for `DASH-54`.
- The Quests page, the page `#player`, the job card on the Phone page, the Employees editor, the changed NPC packages note, and the new settings, actions, triggers, messages and questions of upstream 2.2.10 to 2.2.25 are in Russian from the reviewed dictionary, those that ViceNet.exe returns to `Mission maker` about the parts and the person included. An error of the AI provider, and what was wrong with a job the model wrote after its third try, show as they are. Identifiers, names of places and names of people stay. Check: the tests named for `DASH-68`, `DASH-69`, `DASH-72`, `DASH-73`, `DASH-74`, `DASH-75` and `I18N-14`.
- The Russian text about answering an offer names the controller's buttons as well as the keys. Check: the tests named for `DASH-70`.
- The text of a `<button>` is looked up in the reviewed dictionary under a key for buttons first, and under the text alone where there is no such key. The word `Run` has both. Check: the tests named for `DASH-71`.

## The dashboard's wizard, voices and knowledge

These requirements cover a new fork script, `web/index.html`, `web/fork_dashboard.js`, `web/fork_i18n_ext.js`, `fork_i18n_ru.json`, `web/API.md`, `actionreg.go`, `web.go` and `traits.go` in `companion/`. They belong to part Q, issue #82. A message is what "The dashboard's saves and pages" says.

## Scenarios

| ID | Example | Given | When (actor and command) | Then (outcome, or "none") |
| --- | --- | --- | --- | --- |
| DASH-34 | The one when the player goes back to OpenRouter | every role on Ollama, except `decisions` on a provider of its own and `default` on OpenRouter with a model the player chose | the player opens the setup wizard, chooses OpenRouter and continues | the roles on Ollama use OpenRouter with ViceNet's default models, and `decisions` and `default` are as before |
| DASH-35 | The one when the Qwen3-TTS language changes | the language `Russian` | the player chooses `Auto`, then clicks `Stream lines` | the box shows `Auto`, and `Auto` is stored after both |
| DASH-36 | The one when voice descriptions are finished in the background | the player started AI descriptions of 40 voices and closed the window, and the job has ended | the player opens the window again, and once more after importing or dismissing them all | first the 40 descriptions are shown for review with no new AI call, then the start list |
| DASH-37 | The one when knowledge is reloaded with unsaved edits | a World Knowledge entry with an unsaved title | the player presses `Reload pack`, then `Restore deleted defaults` | the title stays after the first. The second asks before the edit is lost, and a refusal changes nothing |
| DASH-38 | The one when a prompt is previewed before it is saved | a person nearby, and an unsaved edit of `dialogue_system` | the player presses `Preview` | the edited text is shown, and the full request, where shown, is titled as made with the saved version |
| DASH-39 | The one when a voice could be cloned | the voice engine ElevenLabs with cloning on, a saved key and a game voice with enough recordings, then the same with one difference at a time: the engine Piper, cloning off, no key, and recordings the player added for one person in place of a game voice | the player opens the ElevenLabs tab | the four with a difference say that the voice is ready to clone, and only the first says that it clones automatically |
| DASH-40 | The one when the wizard meets a working voice setup | cloning is off, and in turn: OpenAI voices with a saved key, and Kokoro voices | the player opens the wizard, leaves the key field empty and continues | the voice provider is still OpenAI, then still Kokoro, and cloning is off |
| DASH-41 | The one when local Whisper is switched on | speech recognition with an empty language, and in another run with `ru` | the player presses `Use it` on the Whisper page | the language stays empty, then `ru` |
| DASH-42 | The one when a voice server is slow to load | Pocket-TTS loading, then Qwen3-TTS loading, then a Living World that cannot start | the player saves a setting of it four times, and in another run none | in the eight seconds after, the dashboard asks for its state as often as with no save, at most once more |
| DASH-43 | The one when a closed window has a job | a bulk clone or a voice description is running, and the player closed its window | the player opens another window and waits ten seconds | the window that was opened stays |
| DASH-44 | The one when the memory model changes | a switch of the memory model that ends well, and another that fails | the player leaves the page open | within five seconds of the end the card shows success, or the reason of the failure, and its button works again |
| DASH-45 | The one when a knowledge entry is copied twice | one World Knowledge entry | the player presses `Duplicate` on it twice and saves | both copies are stored |
| DASH-46 | The one when a recording is chosen before its key | the upload of a voice recording, with no key typed | the player chooses a file, then types the key and chooses the same file again | first a message says that the key is missing, then the recording is added |
| DASH-47 | The one when single pages show text | the API page with a `###` heading, a new action and a new trigger, and a vision call on AI Requests | the player opens each | the heading has no `#`, each new file's first line holds `<name>`, and the call shows its request as readable text |
| DASH-48 | The one when a change to a person is reported | a person's page | the player takes a red shirt off them, and then asks for their usual day while no AI answers | the first message does not say that the shirt is on, and the button of the second has its own label again |
| DASH-49 | The one when two traits change quickly | a person's traits | the player changes two traits within 350 milliseconds | both are stored |
| DASH-50 | The one when a mod's action gets a number | an action of a mod with the parameter `amount` | the player sends `{"amount":50}` from the dashboard | the mod receives `50` |
| DASH-51 | The one when the provider tables are read on a common screen | the language `ru`, and a browser window 1,366 pixels wide | the player opens the providers table and the keys table | every column is visible without scrolling sideways |
| DASH-52 | The one when a mod author reads the API page | none | the test compares `companion/web/API.md` with the program | the page names `confidant` as a level with the player only, 4,000 kept AI calls and the meeting state `scheduled`. It says that a visitor within 120 metres comes as they are, and so does one within 250 metres who is in a car or while the player is indoors. It says that `POST /events/mod` takes the sender from `sender_name` or the header, and that `DELETE /actions/{name}` removes only actions a mod registered through the API |
| DASH-53 | The one when a mod deletes an action that is not its kind | ViceNet's own action `JoinSyndicate`, and an action registered through the API | a client sends `DELETE /api/v1/actions/{name}` for each | HTTP 404 and the first still works, then HTTP 200 and the second is gone |
| DASH-55 | The one when a story of the Living World is listed | a visit that started 5 minutes ago | the player opens the page with the stories | the card says `started 5 minutes ago`, with one `ago` |
| DASH-56 | The one when a voice server is reinstalled | Qwen3-TTS installed, and in another run Pocket-TTS | the player presses `Reinstall` and accepts the question | ViceNet is asked to reinstall that server |
| DASH-57 | The one when Whisper installs in a hidden tab | an install of Whisper is running, and the browser tab is hidden | ten seconds pass, then the player returns to the tab | the page asks for no state while hidden, and shows the current progress after the return |
| DASH-58 | The one when an item arrives while the player's bio is open | the player's items `phone, map`, and the bio open for editing on the page `#player` | an NPC gives the player `lighter`, the player gives `map` away, and then adds `gum` on the page and saves | the stored items are `phone`, `lighter` and `gum` |
| DASH-59 | The one when a settings request holds a value it may not change | none | a client sends `ElevenLabs_Key` with a volume of 1 to `POST /api/settings`, and then a hearing radius of 30 with the text `loud` as the volume | the key is as before and the volume is 1, and the second request answers HTTP 400 and changes neither value |
| DASH-60 | The one when a trait is moved while the AI writes | a person's traits, and `Rewrite with AI` is running | the player moves one trait, and the answer arrives after it | that trait is as the player set it, and the others are the AI's |
| DASH-61 | The one when a label is typed with a space at its end | a script and a street, each with a field for its label | the player types ` a robbery ` and saves it, and the game then reports a new script or street | the label is stored and shown without the outer spaces, and the page shows what the game reported |
| DASH-62 | The one when a contact disappears during a text | the contacts Shawn and Maria, and a text typed to Shawn | Shawn stops being a contact, and the page refreshes | the text is never in a field that sends to Maria |
| DASH-63 | The one when the pause between texts is cleared | `at most every` 45 minutes on the Phone page | the player clears the field and leaves it | 45 stays stored, and a message says that the field needs a number |
| DASH-64 | The one when dates are shown in Russian | the language `ru` in a browser set to English, and a person last seen on 5 December | the player opens the NPCs page | the date is `5 дек.` with the time, and no text sent for translation holds a date |
| DASH-65 | The one when only one of the two AI roles for traits has a key | the role `meta` has no key, and `CharacterProfileGeneration` has one | the player presses `Rewrite with AI` | the traits are the AI's |
| DASH-66 | The one when the wizard is only walked through | most roles on Ollama, two of them on a second model of it, `default` on OpenRouter, Kokoro voices, and an empty speech language | the player opens the wizard and goes through each step without a change | Ollama is the provider the wizard shows as chosen, and the roles, the voices and the empty speech language are as before |
| DASH-67 | The one when the player switches the character with "Your character" open | the page `#player` open as Lucia, with an unsaved change to the biography, then with none | the player switches to Jason and saves, then switches back to Lucia | the change is stored for Lucia and Jason's biography stays as it was. Without an unsaved change, the page shows the name and the biography of the current character within 10 seconds |

## Requirements

- Choosing OpenRouter in the wizard moves each role that uses another provider, except `decisions`, to OpenRouter. Check: the tests named for `DASH-34`.
- The Qwen3-TTS box shows and keeps the language that was stored last. Check: the tests named for `DASH-35`.
- Finished voice descriptions stay open for review until each is imported or dismissed. Check: the tests named for `DASH-36`.
- No World Knowledge button drops an unsaved edit without a question, and two copies of an entry never share a name. Check: the tests named for `DASH-37` and `DASH-45`.
- The preview shows the unsaved text and says which version a full request used. Check: the tests named for `DASH-38`.
- The clone tab promises automatic cloning only where the tab's engine is in use, cloning is on, a key is saved, and the voice is one of the game's with enough recordings. Check: the tests named for `DASH-39`.
- The wizard never changes whether cloning is on, and keeps the voice provider in use unless the player picks another engine or types a key. Check: the tests named for `DASH-40`.
- Switching to local Whisper keeps the stored speech language. Check: the tests named for `DASH-41`.
- A status display asks for its state in one loop at most, and a closed window never replaces another. Check: the tests named for `DASH-42` and `DASH-43`.
- The memory model's card follows the switch to its end. Check: the tests named for `DASH-44`.
- An upload without a key says so. Headings, file templates and vision calls are readable. Messages and labels tell what happened. Check: the tests named for `DASH-46`, `DASH-47` and `DASH-48`.
- Every changed trait is stored, and a mod's action gets each value the player typed. Check: the tests named for `DASH-49` and `DASH-50`.
- The providers table and the keys table fit a window 1,366 pixels wide in Russian. Check: the tests named for `DASH-51`.
- The API page states what the program does, and the API removes only the actions it registered. Check: the tests named for `DASH-52` and `DASH-53`.
- The wizard opens with the provider most roles use, and a step without a change stores nothing over the roles, the voices or the speech language. Check: the tests named for `DASH-66`.
- A time that passed is written with one `ago`, and in Russian a date has its Russian month and is never sent for translation. Check: the tests named for `DASH-55` and `DASH-64`.
- `Reinstall` works for both local voice servers, and the Whisper page asks for no state in a hidden tab. Check: the tests named for `DASH-56` and `DASH-57`.
- Items the player gained or gave away while the bio was open stay so after a save. Check: the tests named for `DASH-58`.
- `POST /api/settings` ignores the providers, roles, keys, plugins and maps it never changes, whatever the case of their name, and stores nothing where one value has a wrong type. Check: the tests named for `DASH-59`.
- A trait the player moves during an AI rewrite keeps the player's value, and the rewrite runs where the role that writes it has a key. Check: the tests named for `DASH-60` and `DASH-65`.
- A saved label never stops the page from refreshing, an unsent text never moves to another contact, and a cleared number on the Phone page keeps the stored one. Check: the tests named for `DASH-61`, `DASH-62` and `DASH-63`.
- "Your character" follows a switch of the character, and an unsaved biography is saved for the character it was opened for. Check: the tests named for `DASH-67`.
- Every new text these scenarios show has an entry in the reviewed Russian dictionary. Check: a test that each new text has an entry, named for `DASH-46`.
