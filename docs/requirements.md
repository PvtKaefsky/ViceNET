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

## Requirements

- Each of the eight capitalizing sites (`tameFillers`, `plainThought`, `varyOpener`, `gameNameFor`, `jobLabel`, `playerBioFor`, and the two in `fsAccount`) upper-cases the first letter of its text and returns valid UTF-8. `playerBioFor` capitalizes only four fixed English field names, so no Cyrillic text reaches it. Check: the tests named for `TEXT-1`, `TEXT-2`, `TEXT-3` and `TEXT-4`.
- ASCII input to those eight sites gives the same result as before this change. Check: the tests named for `TEXT-4`.
- The cuts in `mapicons.go` and `names.go` keep their byte limits and never split a UTF-8 sequence. Check: the tests named for `TEXT-5`.
- A notice's title and body are each capped to 250 bytes after translation, as the English ones are before it, so translation adds no bytes beyond the English caps to the plugin's 700-byte entry. Check: the tests named for `TEXT-6`.
- `translatable` returns `false` for text that holds no Latin letter, and keeps its other conditions, so neither `tr()` nor `POST /api/i18n/translate` sends such text to the AI translator. Check: the tests named for `TEXT-7`.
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

## Requirements

- `tokens()` and `grWords()` find words in any script. Check: the tests named for `MEM-1` and `MEM-5`.
- `tokens()` and `grWords()` give the same tokens as at `0d1ae59` for ASCII text. Check: the tests named for `MEM-2`, and `TestGroupMentionsAndMembers` in `companion/v122_test.go`, which scores English lines with `grSimilar`.
- `localEmbed` of text that holds a word returns a vector that is not all zero. Check: the tests named for `MEM-3`.
- At load, the companion re-embeds each offline memory whose stored vector has 384 dimensions and differs from `localEmbed` of its text, where the new vector is not all zero. An offline memory is one saved by `local-hash-384`, or one saved with no model name while no remote embedding provider is configured. With no embedding provider, a memory stored with a zero vector before this change is then recalled by a query that shares its words. Check: the tests named for `MEM-4`.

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

These requirements cover `speechLabelRe` (`companion/actions.go`), `payWordRe` (`companion/buckmoney.go`) and `rpIntroRe` (`companion/rapport.go`). Every other English-only heuristic stays English-only.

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
- Choosing a language switches no TTS engine, TTS model or speech recognition provider. Check: the tests named for `VOICE-1`.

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
| PAD-5 | The one when a combination is saved | the phone bound to L1 + Triangle | the companion saves `config.json` and loads it again | the binding is `131270` (`0xC6` with bit 17), and `keyName` gives `L1 + Triangle / LB + Y` |
| PAD-6 | The one when L1 + Triangle is pressed | the phone bound to L1 + Triangle and push-to-talk to Triangle | the player holds L1 and presses Triangle | the phone binding fires, and push-to-talk does not |
| PAD-7 | The one when Triangle is pressed alone | the bindings of PAD-6 | the player presses Triangle with L1 up | push-to-talk fires, and the phone binding does not |
| PAD-8 | The one when an extra button is held | the phone bound to L1 + Triangle | the player holds L1 and R1 and presses Triangle | the phone binding fires |
| PAD-9 | The one when a held button is released first | push-to-talk bound to L1 + Triangle | the player holds L1, presses Triangle, releases L1, then releases Triangle | recording continues after L1 is released, and stops when Triangle is released |
| PAD-10 | The one when VISE reads no controller | none | the apps script's status report says VISE reads no controller | the companion logs it, and the dashboard's state shows that no controller is read |
| PAD-11 | The one when a HUD hint names a button | push-to-talk bound to `0xC6` | the companion builds the HUD hint that names the push-to-talk key | the hint names `Triangle / Y` |
| PAD-12 | The one when the talk key is a combination | the talk key bound to L1 + Triangle | the companion sends `NPCKEY` | the field is `198` |
| PAD-13 | The one when two combinations tie | the phone bound to L1 + Triangle and push-to-talk to R1 + Triangle | the player holds L1 and R1 and presses Triangle | `keyIs` matches both bindings, and the companion runs push-to-talk, the one of the two it checks first |
| PAD-14 | The one when a keyboard binding has modifiers | the text box bound to Ctrl + Shift + N (`0x34E`) | the companion matches an N press with Ctrl and Shift held, then an N press with no modifier held, and calls `keyName` on the binding | the first matches, the second does not, and the name is `Ctrl+Shift+N`, as at `0d1ae59` |
| PAD-15 | The one when the touchpad and the PS button are combined | none | the companion saves the phone bound to Touchpad + PS, loads `config.json` again, and calls `keyName` on the binding | the binding is `536871123` (`0xD3` with bit 29), and the name is `Touchpad + PS / Touchpad + Guide` |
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

These requirements cover the `ViceNet Settings` row that the plugin registers in the game's pause menu through VISE's pause menu API, and ViceNet's settings page that it opens. VISE 0.9.0 never calls the row's select callback (VISE #357). VISE 0.9.1 fixes it and keeps ABI 1.10.

| Message | Direction | Format | Sent |
| --- | --- | --- | --- |
| `PAUSELABEL` | companion to plugin | `PAUSELABEL\t<label>`, the label as `hudText` gives it, in UTF-8, at most 255 bytes, cut on a code point boundary | with `KEYS`, on connect and on every config change |
| `KITWORDS` | companion to plugin | `KITWORDS\t<Select>\x1F<Exit>\x1F<Back>\x1F<On>\x1F<Off>`, each word as `hudText` gives it: Russian with the language `ru`, English otherwise | with `PAUSELABEL` |
| `vicenet_page` | Luau script to plugin, on `vise.events` | `{ open = <bool> }` | each time ViceNet's settings page opens or closes |

## Scenarios

| ID | Example | Given | When (actor and command) | Then (outcome, or "none") |
| --- | --- | --- | --- | --- |
| PAUSE-1 | The one when the label is sent in Russian | the language `ru` | the companion sends the game settings | it sends `PAUSELABEL` with `Настройки ViceNet` and `KITWORDS` with the dictionary's five words |
| PAUSE-2 | The one when the label is sent in English | the language `en` | the companion sends the game settings | it sends `PAUSELABEL` with `ViceNet Settings` |
| PAUSE-3 | The one when the toasts show in Russian | the language `ru` | the player switches ViceNet AI off and on | the toasts show the dictionary's Russian |
| PAUSE-4 | The one when the phone key is not F2 | the language `ru` and the phone bound to F3 | the companion builds the `game_phone` row | its description is the dictionary's Russian with `F3` |

## Requirements

- `vnPauseSelect` writes one line to the plugin's log each time it runs. Check: a read of the diff of `plugin/src/vicenet.cpp`, and in game on VISE 0.9.0, the log shows whether it ran.
- On select, the plugin calls `set_pause_page_active` for its row with `1`, opens ViceNet's settings page and returns `1`. Check: in game on VISE 0.9.1 or later, the row opens ViceNet's page.
- While ViceNet's page is open, the row's `on_command` handler consumes every pause menu command, so the D-pad and Circle work the page and not the pause menu. Check: in game on VISE 0.9.1 or later.
- When the Luau script reports `{ open = false }` on `vicenet_page`, the plugin calls `return_to_pause_entry` for its row, so closing the page returns to the row. Check: in game on VISE 0.9.1 or later, Circle on the page comes back to the pause menu.
- The companion sends the row's label as `hudText("ViceNet Settings")` in `PAUSELABEL`. Check: the tests named for `PAUSE-1` and `PAUSE-2`.
- Where the label differs from the registered one, the plugin unregisters the row and registers it again with the new label on a script tick while the pause menu is closed. The row may then move below other mods' rows. Check: in game, `Настройки ViceNet` shows in the pause menu with the language `ru`.
- ViceNet's Luau shows the five `KITWORDS` in place of VISE ui_kit's `Select`, `Exit`, `Back`, `On` and `Off` on ViceNet's page, and VISE is unchanged. Check: the tests named for `PAUSE-1`, and in game, the page's buttons in Russian.
- The toasts `ViceNet AI on` and `ViceNet AI off: no AI calls until you switch it back on` have entries in the reviewed dictionary. Check: the tests named for `PAUSE-3`.
- The `game_phone` row's description names the bound phone key in every language. Check: the tests named for `PAUSE-4`.

## The phone with a controller

These requirements hold in both phone versions: `native`, drawn on the game phone from `APPPHONE`, and `standalone`, ViceNet's own panel. A controller code reaches `uiKey` as a key code from `0xC3` to `0xD4`. A suggestion is a reply the phone offers the player in a conversation.

| Button | Contact list and other lists | A conversation |
| --- | --- | --- |
| D-pad Up, D-pad Down | move the cursor | pick a suggestion |
| Cross | open, or press the row | send the message field where it holds text, else the picked suggestion |
| Circle | go back, or close the phone on its first page | clear the message field where it holds text, else go back |
| Square | remove a contact, with two presses as Delete does | ask for new suggestions |
| L1, R1 | none | scroll the conversation up and down |
| D-pad Right | open a group's settings | open the group's settings, in a group conversation |

| Message | Direction | Format | Sent |
| --- | --- | --- | --- |
| `APPPHONE` contact item | companion to plugin | fields are counted from 1, the item kind being field 1; the item `c` or `C` gains a seventh field, `1` while the contact is typing and `0` otherwise | in every `APPPHONE` |
| `APPPHONE` suggestion item | companion to plugin | an item of the new kind `s`, or `S` for the picked one, whose field 2 is the suggestion's text, after the conversation's last message item; the native view's `drawThread` draws it as a selectable row above the text bar, since it draws every unknown kind as a message bubble | in `APPPHONE` while a conversation is open and suggestions are ready |
| `PHONECTL` | companion to plugin | `PHONECTL\t1` when ViceNet's phone opens and `PHONECTL\t0` when it closes | in either version |

## Scenarios

| ID | Example | Given | When (actor and command) | Then (outcome, or "none") |
| --- | --- | --- | --- | --- |
| PHONE-1 | The one when the contact list is worked with a controller | each phone version, the contact list open with three contacts | the player presses D-pad Down, Cross, then Circle | the cursor moves to the second contact, its conversation opens, and the list shows again |
| PHONE-2 | The one when a contact is removed with Square | each phone version, the contact list open | the player presses Square twice on a contact | the contact is removed, as with two presses of Delete |
| PHONE-3 | The one when a conversation is scrolled | each phone version, a conversation longer than the screen | the player presses L1 | the conversation scrolls up, as with the keyboard's Up |
| PHONE-4 | The one when a group's settings are opened | each phone version, a group selected in the list | the player presses D-pad Right | the group's settings open |
| PHONE-5 | The one when a conversation opens with an AI provider | a stub `chat` for the `meta` role that returns three replies | the player opens a conversation | the companion asks `meta` once, with `langNote()` in the prompt, and the phone shows the three replies |
| PHONE-6 | The one when a suggestion is sent | PHONE-5's suggestions, in a one-person conversation and then in a group conversation | the player presses D-pad Down and Cross | the second suggestion goes through `playerTexts` in the first, and through `playerTextsGroup` in the second |
| PHONE-7 | The one when a new message arrives | PHONE-5's suggestions | a new message arrives in the conversation | the companion asks `meta` again, and shows no suggestion until the answer arrives |
| PHONE-8 | The one when new suggestions are asked for | PHONE-5's suggestions | the player presses Square in the conversation | the companion asks `meta` again |
| PHONE-9 | The one when there is no AI provider | no AI provider | the player opens a conversation | no suggestion shows, and no AI call is made |
| PHONE-10 | The one when a reply is dictated | push-to-talk bound, a conversation open, and a stub recognizer that returns `I'm on my way` | the player holds and releases push-to-talk, then presses Cross | the message field holds `I'm on my way` after the release, no nearby NPC hears it, and Cross sends it |
| PHONE-11 | The one when a dictated reply is cleared | PHONE-10 after the release | the player presses Circle | the field is empty and the conversation stays open |
| PHONE-12 | The one when Russian times are shown | the language `ru`, and messages from 15:04 today and from 15:04 two days ago | the phone shows their stamps | the stamps use the 24-hour clock, such as `Сегодня, 15:04`, with no `AM` or `PM` |
| PHONE-13 | The one when the phone shows its fixed rows in Russian | the language `ru` | the companion builds the contact list, the group page, the add-number page and a conversation in each version | `+ New group`, `+ Add contact by number`, `Archived chats (#)`, `< Back to messages`, `typing...`, `Name: (type a name)`, `Phone number`, `Text message`, `You: `, `Meeting at ...`, `Save failed` and `Saved: ...` show in Russian, uncut |
| PHONE-14 | The one when a contact's subtitle is shown in Russian | the language `ru`, and a contact whose label is `Bartender` and whose relation level is `met once` | the phone shows the contact | the subtitle is the Russian of both parts, and the stored relation level is still `met once` |
| PHONE-15 | The one when the native view marks typing | a contact that is typing | the companion builds `APPPHONE` | the contact item's seventh field is `1` |
| PHONE-16 | The one when the phone is opened from the tile while open | ViceNet's phone open in a conversation | the player taps the ViceNet tile on the game phone | the conversation stays open |
| PHONE-17 | The one when a controller is reported | the apps script's status report says VISE reads a controller | the companion builds the contact list's hint | the hint names `Cross` and `Circle` and no keyboard key |

## Requirements

- In both versions, the controller buttons work the phone's pages as the button table states, and the keyboard works them as before this change. Check: the tests named for `PHONE-1`, `PHONE-2`, `PHONE-3` and `PHONE-4`.
- In a conversation, the phone offers three suggestions written by the `meta` role in the chosen language, from the context the NPC's own reply gets: the history, the contact's relation, open plans and meet-ups, and what the NPC last asked. Check: the tests named for `PHONE-5`.
- The phone asks for suggestions when a conversation opens, after each new message and on Square, keeps them per conversation until a new message arrives, and shows none while it waits. Check: the tests named for `PHONE-5`, `PHONE-7` and `PHONE-8`.
- A sent suggestion goes through the function typed text goes through. Check: the tests named for `PHONE-6`.
- With no AI provider, no suggestion shows and no call is made for one. Check: the tests named for `PHONE-9`.
- In a conversation, push-to-talk puts the recognized text into the message field and talks to no NPC. Cross sends it, Circle clears it, and typing on the keyboard works as before. Check: the tests named for `PHONE-10` and `PHONE-11`.
- The phone's hints name controller buttons while the companion reports a controller, and keys otherwise. Check: the tests named for `PHONE-17`.
- With the language `ru`, phone stamps and the phone's clock use the 24-hour clock. Check: the tests named for `PHONE-12`.
- The phone's fixed rows, labels, relation levels, clock and stamp forms have entries in the reviewed dictionary, and the native view translates every field it shows. Check: the tests named for `PHONE-13` and `I18N-4`.
- Phone text is translated before it is cut to its width. Check: the tests named for `PHONE-13`.
- Composed phone text is translated at display time, and stored relation levels, names and thread data stay as stored. Check: the tests named for `PHONE-14`.
- The native view colours `typing...` from the contact item's seventh field, in every language. Check: the tests named for `PHONE-15`, and a read of the Luau the plugin writes.
- While ViceNet's phone is open, in either version, the game phone's own controls are off. Check: in game, the game phone does not react while ViceNet's phone is open.
- Opening ViceNet's phone from the tile keeps a phone page that is already open. Check: the tests named for `PHONE-16`.
- When the player puts the game phone away, the log and the dashboard's status line say that the game phone is put away, and neither says that VISE lacks a feature. Check: a read of the status strings, and the dashboard's status line after the phone is put away.

## English left in Russian

These requirements cover the dashboard (`companion/web/index.html` and fork JavaScript) and in-game text with the language `ru`. An excluded route is one of `#memory`, `#feed`, `#calls`, `#conversations`, `#bus`, `#events`, `#prompts`, `#log` and `#apidoc`. Page chrome is headings, table headers, buttons, labels, `.lead`, `.k`, `.note`, `summary`, placeholders, titles and tooltips. A data cell is any other text in `#main` of an excluded route. A template is a dictionary entry whose key holds the placeholders `{1}`, `{2}` and so on, each standing for one or more characters, and whose value holds the same placeholders. Each placeholder takes the fewest characters that let the rest of the template match, from left to right. Where several templates match, the one with the most literal characters wins.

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

## Requirements

- `hudText` and `i18nGet` translate a string that has no whole-string entry through the template that matches it, and a whole-string entry wins over a template. Check: the tests named for `I18N-7` and `I18N-9`.
- A captured part is looked up again, and a part with no entry, such as a name, stays as it is. Check: the tests named for `I18N-7`, `I18N-8` and `I18N-17`.
- Template results are cached, so a string matched once is not matched again. Check: the tests named for `I18N-10`.
- `tr()` queues no AI call for a string a template matches. Check: the tests named for `I18N-9`.
- Choice answers and the MANAGE group's heading and choices are translated for display, and their callbacks still run by answer index. Check: the tests named for `I18N-11`.
- Map blip labels in `BLIP` and `UI blip` are translated through the templates. Check: the tests named for `I18N-12`.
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
| CYRNAME-4 | The one when the original is kept | CYRNAME-2 | the companion saves the NPC, builds a prompt for any AI role that names the NPC, logs a line that names the NPC, and answers each API request the `#npcs` page and the NPC's page send | each holds `Ray Reyes` and no `Рэй Рейес` |
| CYRNAME-5 | The one when another language is chosen | the language `en`, or `de` | the NPC `Ray Reyes` speaks | the subtitle shows `Ray Reyes`, and `meta` is not asked for a name |
| CYRNAME-6 | The one when no AI can answer | the language `ru` and no usable `meta` role | the NPC `Ray Reyes` speaks | the subtitle shows `Ray Reyes`, and no AI call is made |
| CYRNAME-7 | The one when the answer is no name | the language `ru`, and in turn four stubs for `meta`, each always returning one answer: two lines, a line with no Cyrillic letter, 81 bytes, and a Cyrillic name holding the byte `0x04` | with each stub, `Ray Reyes` speaks 50 times over five minutes | with each stub, `meta` is asked three times, at least 60 seconds apart, no answer is cached, and the subtitle shows `Ray Reyes` |
| CYRNAME-8 | The one when a name equals a dictionary key | the language `ru`, the dictionary entry `Driver`, and an NPC named `Driver` whose name form is `Драйвер` | the companion shows the NPC's subtitle and a fixed string `Driver` | the subtitle's name is `Драйвер`, and the fixed string is the dictionary's value |
| CYRNAME-9 | The one when the companion starts again | CYRNAME-1 after the answer | the companion restarts and the NPC speaks | the subtitle shows `Рэй Рейес`, and `meta` is not asked again |
| CYRNAME-10 | The one when the dashboard shows names | the language `ru`, and CYRNAME-1 after the answer | a headless browser opens `#npcs`, then the NPC's page | the list shows `Рэй Рейес`, the NPC's page shows `Рэй Рейес` and `Ray Reyes`, the name form comes from the `dict` of `GET /api/i18n`, and every other API reply the pages read holds `Ray Reyes` |
| CYRNAME-11 | The one when a name is shown again before the answer | the language `ru`, a stub `meta` that answers after two seconds, and the NPC `Ray Reyes` with no name form | the NPC speaks three times within one second | `meta` is asked once |
| CYRNAME-12 | The one when no name form is needed | the language `ru`, the NPC `Михаил`, and the player's own lines labelled `You` | each speaks | no `meta` call is made, the NPC's subtitle shows `Михаил`, and `You` shows the dictionary's Russian |

## Requirements

- The name writer asks `meta` for a name's Cyrillic form the first time ViceNet shows that name to a Russian player, at most one call at a time per name, and never again once the cache holds the name form. Check: the tests named for `CYRNAME-1`, `CYRNAME-9` and `CYRNAME-11`.
- A name that holds a Cyrillic letter, and the label `You`, which the dictionary translates, get no call and no name form. Check: the tests named for `CYRNAME-12`.
- After a failed call or a rejected answer, the name writer asks for that name again no sooner than 60 seconds later, and at most three times in all per name while the companion runs. Check: the tests named for `CYRNAME-7`.
- The name writer's prompt gives the original name and asks for that name written in Cyrillic as Russian text writes it, and for nothing else. Check: the tests named for `CYRNAME-1`, and the prompt in the implementing part's report.
- The name writer accepts an answer only where it is one line, valid UTF-8, at most 80 bytes after trimming, holds a Cyrillic letter, and holds no control character. Any other answer is not cached, and the name shows as it is. Check: the tests named for `CYRNAME-7`.
- The name form is kept in the cache `i18n\ru.json` under a key that no `tr()` key and no dashboard key can equal, and the cache keeps its format and the entries it holds. Check: the tests named for `CYRNAME-8` and `CYRNAME-9`.
- Until the cache holds a name form, the name shows as it is. Check: the tests named for `CYRNAME-1` and `CYRNAME-6`.
- With a language other than `ru`, or with no usable `meta` role, names show as they are and no AI call is made for a name. Check: the tests named for `CYRNAME-5` and `CYRNAME-6`.
- A Russian player sees the display name in subtitles, overhead lines, the phone, notices, the talk prompt and the dashboard. The talk prompt applies `TEXT-8` to the display name. The game's own subtitles get no line, since `nativeSubtitle` in `companion/nativehud.go` always returns `false`, and are out of scope. Check: the tests named for `CYRNAME-2` and `CYRNAME-10`.
- The labels ` (whispering)`, ` (to themselves)` and ` (on the phone)` show through the dictionary's templates `{1} (whispering)`, `{1} (to themselves)` and `{1} (on the phone)`, with the display name in place of `{1}`. The ` (to <name>)` that `companion/convo.go` and `companion/dialogue.go` build reaches only AI prompts and stays as it is. Check: the tests named for `CYRNAME-3`.
- The name form is for display only. Stored names, the names in AI prompts, saves, `ViceNet.log` and every API reply that carries a name keep the original. The one exception is the `dict` of `GET /api/i18n`, which serves the cache and so the name forms the dashboard shows. Check: the tests named for `CYRNAME-4` and `CYRNAME-10`.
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
| all three speech-to-text slots were taken in the last 12 seconds | `three lines already being written down` |
| no audio was captured for the clip | `no audio captured` |
| the clip's level is below 300 | `too quiet (level <level>)` |
| speech-to-text returned an error | `speech-to-text error: <error>` |
| the text was taken as noise: under 2 or over 240 characters, a known junk phrase such as `thanks for watching`, or music that `cleanVanillaText` rejects | `taken as noise` |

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
- How game lines are captured and transcribed, the checks that drop them, `overhead_vanilla`, `subtitle_mode` and their defaults stay as they are. Check: a read of the diffs of `companion/vanilla.go`, `companion/voices.go` and `companion/convo.go`.
