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

## Requirements

- Each of the eight capitalizing sites (`tameFillers`, `plainThought`, `varyOpener`, `gameNameFor`, `jobLabel`, `playerBioFor`, and the two in `fsAccount`) upper-cases the first letter of its text and returns valid UTF-8. `playerBioFor` capitalizes only four fixed English field names, so no Cyrillic text reaches it. Check: the tests named for `TEXT-1`, `TEXT-2`, `TEXT-3` and `TEXT-4`.
- ASCII input to those eight sites gives the same result as before this change. Check: the tests named for `TEXT-4`.
- The cuts in `mapicons.go` and `names.go` keep their byte limits and never split a UTF-8 sequence. Check: the tests named for `TEXT-5`.
- A notice's title and body are each capped to 250 bytes after translation, as the English ones are before it, so translation adds no bytes beyond the English caps to the plugin's 700-byte entry. Check: the tests named for `TEXT-6`.
- `translatable` returns `false` for text that holds no Latin letter, and keeps its other conditions, so neither `tr()` nor `POST /api/i18n/translate` sends such text to the AI translator. Check: the tests named for `TEXT-7`.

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
| I18N-4 | The one when a HUD or settings string has no entry | none | the test collects every fixed string of the HUD from `companion/ui.go` and of the settings page from `companion/gamesettings.go` | each has an entry in the dictionary |
| I18N-5 | The one when an NPC's words reach the HUD in Russian | the language `ru`, and a HUD surface from `companion/ui.go` showing an NPC's name and speech | the companion builds that surface | the name and the speech are shown as they are, and neither is queued for the AI translator |
| I18N-6 | The one when another language is chosen | the language `de`, and a cache entry for a key the Russian dictionary has | the companion translates that key | the cache's German value, as before this change |

## Requirements

- With the language `ru`, the dictionary's value wins over the cache for every key the dictionary has, and the cache serves every key it lacks. Check: the tests named for `I18N-2`.
- The dictionary is loaded through a fork seam, without a change to `i18nLoadLocked`, and the cache keeps its format, its location and the entries it holds. Check: the tests named for `I18N-2`.
- The dictionary is served to the dashboard through `GET /api/i18n` like any cache entry, and works with no AI provider. Check: the tests named for `I18N-1`, and the probe's `ru-dictionary` check.
- The dictionary is valid JSON, has no empty value, and each value holds as many `#` as its key. Check: the tests named for `I18N-3`.
- The dictionary has an entry for every fixed string of the in-game UI: notices, the phone, the HUD from `companion/ui.go`, and the settings page from `companion/gamesettings.go`. Check: the tests named for `I18N-4`.
- The dictionary has an entry for every fixed string of the dashboard (`companion/web/index.html`): its text and its `placeholder`, `title` and `data-tip` attributes. Check: the dashboard screenshots in Russian, which show no English fixed string.
- The HUD from `companion/ui.go` and the settings page from `companion/gamesettings.go` show the dictionary's Russian for their fixed strings, and send NPC speech and names to no translator. Check: the tests named for `I18N-5`.
- Names of people, places and brands, and the name ViceNet, stay untranslated in the dictionary. Check: the tests named for `I18N-3`, for ViceNet.
- Text upstream keeps ASCII with `asciiOnly`, such as the `TALK - NAME` prompt and the phone roles, stays as it is. Check: `TestPitch` in `companion/pitch_test.go`, which tests `asciiOnly`.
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

- A line that holds a character its font's atlas lacks is drawn in VISE's default font, and its width is measured in that font, so wrapping and fitting match what is drawn. Check: in game with the language `ru`, subtitles, overhead lines, the text box, the phone and notices show Cyrillic with no `?`.
- Whether an atlas draws Cyrillic is checked once per font handle, and a handle whose atlas draws Cyrillic draws every line in its own font. Check: the in-game check of the line above, and a read of the Luau the plugin writes.
- `HSUB` stays as it is. Check: the diff of `plugin/src/vicenet.cpp`.
- `fit` and `tail` cut text on code point boundaries. Check: in game, a cut Russian line ends in a whole letter with no `?`.
- Typed keys are converted with the keyboard layout of the foreground window's thread, so the Russian layout types Cyrillic and the English layout types Latin. Check: in game, typing in the text box with each layout.
- Dead keys and AltGr behave as before this change. Check: in game, typing an accented letter through a dead key and a letter through AltGr in the text box.

## Controller bindings

A controller button is stored as its Windows `VK_GAMEPAD_*` code, from `0xC3` to `0xD2`, in the existing key fields of `config.json`. A combination is one or more held buttons and a firing button. It is stored as the firing button's code in the low byte and the held buttons as a 16-bit mask in bits 12 to 27, where bit `12 + (code - 0xC3)` stands for the button with that code. The mask holds no bit for the firing button, and a controller binding sets none of the modifier bits `0x100`, `0x200` and `0x400`. Every stored value is below 2^31. An upstream build reads a combination as its firing button alone. The PS button and the touchpad have no such code and cannot be bound. A binding holds keys or buttons, never both.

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

A combination is named by its PlayStation names joined with ` + `, held buttons first in code order and the firing button last, then ` / `, then its Xbox names in the same order. A button with one name, such as `D-pad Up`, takes it on both sides.

## Scenarios

| ID | Example | Given | When (actor and command) | Then (outcome, or "none") |
| --- | --- | --- | --- | --- |
| PAD-1 | The one when every button is named | none | the companion calls `keyName` on each code from `0xC3` to `0xD2` | the name the table gives for it |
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

## Requirements

- Every binding the dashboard offers, the talk key included, accepts a key, a key with modifiers, a controller button or a combination. Check: on the dashboard, binding push-to-talk to Triangle and the phone to L1 + Triangle with a DualSense.
- `keyName` and the dashboard's `keyLabel` name buttons and combinations as the table and the naming rule state. Check: the tests named for `PAD-1` and `PAD-5`, and the dashboard check of the line above.
- `keyIs` matches a button binding on that button's press and release events. Check: the tests named for `PAD-2`.
- `bindKeys` holds every code from `0xC3` to `0xD2`, so the in-game settings rows cycle through single buttons as well as keys, and a row whose binding is a combination shows its name. Check: the tests named for `PAD-3`.
- `KEYS` keeps its format and carries each stored binding value. `NPCKEY` keeps its format and carries the low byte of the talk binding, its firing button. Check: the tests named for `PAD-4` and `PAD-12`.
- The encoding of keyboard bindings already in `config.json` is unchanged. Check: the tests named for `PAD-14`.
- A combination fires when its firing button goes down while every held button of its mask is down, whatever other buttons are down, and ends when its firing button is released. Check: the tests named for `PAD-6`, `PAD-8` and `PAD-9`.
- Of the bindings one press completes, only those with the most buttons match. Where two such bindings have the same count, both match, and the companion runs the first in its own order, as it does for two actions bound to one key. Check: the tests named for `PAD-6`, `PAD-7` and `PAD-13`, which check the match. Which of two tied bindings runs has no automated check.
- Push-to-talk on a button or combination stops on the firing button's release, as it does for a key. Check: the tests named for `PAD-2` and `PAD-9`.
- A Luau script the plugin writes reads the controller through `vise.input.pad_*` each tick and emits an event on each button's press and release. Check: a read of the Luau the plugin writes, and in game, push-to-talk on Triangle.
- The plugin subscribes to those events where VISE reports the `"events"` capability, and turns every button's press and release, bound or not, into the key event a key gives, through a path into its key ring that is safe for a second producer. Check: in game, push-to-talk on Triangle, and the build of the plugin.
- A button or combination bound to the text box starts capturing typed keys at once, as the keyboard key does. Check: in game, keys typed right after the button arrive in the text box.
- Push-to-talk on a button starts and stops within two frames of the press and the release. Check: in game, holding Triangle records and releasing it sends with no word lost at either end, and the delay the report gives.
- Without VISE 0.5.0 or later, without the `"events"` capability or without a controller, every keyboard binding works as before this change. Check: in game with the controller unplugged, and the tests named for `PAD-14`.
- The companion learns from the apps script's status report whether VISE reads a controller, and logs it. Check: the tests named for `PAD-10`.
- The dashboard says next to a controller binding that the game still sees every bound button, and, where VISE reads no controller, that none is read. Check: a dashboard screenshot of the keybind section.
- While a keybind button listens, the dashboard reads the browser's standard Gamepad mapping, maps each button to its code, and turns buttons pressed together into a combination when one of them is released, with the last one pressed as the firing button. Check: on the dashboard, holding L1 and pressing Triangle while the phone's keybind button listens gives `L1 + Triangle / LB + Y`.
- A listening keybind button says `Press a key, a key combination, a controller button or a button combination`. Check: a dashboard screenshot of the keybind section.
- A HUD hint that names a bound key names a bound button or combination the same way. Check: the tests named for `PAD-11`.
- Every new UI string has an entry in the reviewed Russian dictionary. Check: the tests named for `I18N-4`, and the dashboard screenshots in Russian.
