# ADR-VIC-70: исправления по итогам полного аудита, русский язык, локальный Whisper, телефон в игре и слияние upstream 2.2.3

- Статус: На рассмотрении
- Дата: 2026-12-22
- Pull request: [#70](https://github.com/PvtKaefsky/ViceNET/pull/70)
- Задачи: #60, #61, #62, #63, #64, #65, #66, #67, #68, #69, #71, #80, #81, #82, #83, #84, #105, #106, #107, #112, #113, #117, #119, #123
- Ответственный: `PvtKaefsky`

## Постановка задачи

Задача, поставленная `PvtKaefsky` 2026-12-21 для [#70](https://github.com/PvtKaefsky/ViceNET/pull/70):

- Провести полный аудит проекта инструментом `ponytail` и исправить всё, что он найдёт.
- Уделить главное внимание русскому языку (шрифты, тексты, голоса, модели), нагрузке локальных моделей на оборудование и их точности, например у Whisper.
- Починить приложение ViceNET в игровом телефоне. Панель советовала поставить `enable_overlay = true` в `vise.ini`, но с этим значением телефон всё равно не работал.

Известные ограничения:

- Правила форка из [CLAUDE.md](../../../CLAUDE.md): код форка лежит в собственных файлах, файлы upstream меняются только там, где иначе нельзя, а изменения `plugin/src/vicenet.cpp` сначала согласуются с `PvtKaefsky`.
- Форк сохраняет номер версии upstream и не выпускает своих версий.
- Остановка: открытый сводный pull request в `main`. Сливает его `PvtKaefsky`.

## Контекст

Аудит шёл от `main` на `0465f1a` (версия 2.1.93) и дал 127 пронумерованных находок. Подтверждённые дефекты записаны в задачах трекера.

- Телефон: значок ViceNET ничего не открывал, если VISE 0.9.1 или новее обнаруживал генерацию кадров. В этом случае VISE не вызывает `on_hud`, а плагин без этого вызова считал телефон недоступным. Настройка `enable_overlay` на это не влияет ([#60](https://github.com/PvtKaefsky/ViceNET/issues/60), [#69](https://github.com/PvtKaefsky/ViceNET/issues/69)).
- Whisper: установка ставила старую сборку для процессора и не могла перейти на сборку для видеокарты. На компьютере с RTX 5070 226 записанных в журнал распознаваний заняли в среднем по 16,0 с ([#61](https://github.com/PvtKaefsky/ViceNET/issues/61)).
- Речь: английские реплики игры распознавались как русские, а русские реплики могли читать голоса, которые умеют только английский ([#62](https://github.com/PvtKaefsky/ViceNET/issues/62)).
- Русские фразы: приказы, суммы, время и имена не распознавались. Например, `отправлю 100 000` отправляло 100 долларов ([#65](https://github.com/PvtKaefsky/ViceNET/issues/65), [#66](https://github.com/PvtKaefsky/ViceNET/issues/66), [#84](https://github.com/PvtKaefsky/ViceNET/issues/84)).
- Данные: повреждённый файл настроек или сохранения заменялся пустым, а смена цепочки сохранений смешивала данные двух цепочек ([#63](https://github.com/PvtKaefsky/ViceNET/issues/63), [#64](https://github.com/PvtKaefsky/ViceNET/issues/64)).
- Панель: сохранение страницы затирало более новые данные, а обновление стирало набираемый текст ([#80](https://github.com/PvtKaefsky/ViceNET/issues/80), [#82](https://github.com/PvtKaefsky/ViceNET/issues/82)).
- Пока шла работа, upstream выпустил версию 2.2.3 (`340db84`), на 14 коммитов новее взятой форком.

## Ограничения

Каждое изменение `plugin/src/vicenet.cpp` одобрено `PvtKaefsky` 2026-12-22 (время UTC):

| Изменение | Pull request | Одобрение |
| --- | --- | --- |
| Телефон открывается по значку без `on_hud` | [#74](https://github.com/PvtKaefsky/ViceNET/pull/74) | 00:07 |
| Остальные ошибки плагина из [#71](https://github.com/PvtKaefsky/ViceNET/issues/71) | [#74](https://github.com/PvtKaefsky/ViceNET/pull/74) | 00:34, выгрузка анимаций, моделей машин и столкновений после использования добавлена в 00:35 |
| Клавиши раскладки в текстовом поле | [#102](https://github.com/PvtKaefsky/ViceNET/pull/102) | 10:43 |
| Спутники убирают оружие после боя и по просьбе | [#116](https://github.com/PvtKaefsky/ViceNET/pull/116) | 12:43 |
| Три строки в `purgeEnt` для новых мест, где upstream хранит человека | [#127](https://github.com/PvtKaefsky/ViceNET/pull/127) | 15:43 |

Поведение в игре не проверяется автоматически: его видно только на компьютере с игрой.

## Решение

Все исправления входят в один сводный pull request [#70](https://github.com/PvtKaefsky/ViceNET/pull/70) из ветки `release/audit-fixes-russian-phone`. Он собран из вложенных pull request. Причины каждой части записаны в её дочернем решении.

### Телефон

- Телефон ViceNET открывается по значку и тогда, когда VISE не вызывает `on_hud` ([ADR-VIC-74](nested/ADR-VIC-74-phone-tile-plugin.md)).
- Подсказка на панели говорит о значке, `enable_overlay` и `frame_gen_compat`. Журнал называет причину, по которой скрыто собственное окно `ViceNet.exe` ([ADR-VIC-73](nested/ADR-VIC-73-phone-hint-overlay-log.md)).
- Русские буквы на экране телефона берутся из картинки, которую поставляет форк. Если она не загрузилась, текст показывается латиницей ([ADR-VIC-101](nested/ADR-VIC-101-phone-tile-cyrillic.md)).
- Номер, который человек назвал вслух по просьбе игрока, сохраняется как контакт. Контактами могут быть и персонажи сюжета ([ADR-VIC-109](nested/ADR-VIC-109-spoken-phone-numbers.md)).
- Сообщения и встречи попадают в недавние события, но только у их участников ([ADR-VIC-90](nested/ADR-VIC-90-remember-texts-meetings.md)).

### Русский язык

- Реплики игры распознаются как английские, а речь игрока на выбранном языке. Русскую реплику, которую не может прочитать выбранный движок, читает русский голос Windows. Если его нет, реплика показывается без звука ([ADR-VIC-76](nested/ADR-VIC-76-russian-speech-voices.md)).
- Русские приказы, суммы, время и описания людей работают как английские ([ADR-VIC-87](nested/ADR-VIC-87-russian-orders-sums.md)).
- Русские имена узнаются в разговоре, приказах, просьбах об одежде и прозвищах ([ADR-VIC-75](nested/ADR-VIC-75-russian-dialogue-names.md), [ADR-VIC-92](nested/ADR-VIC-92-minor-outfits-russian-names.md), [ADR-VIC-94](nested/ADR-VIC-94-russian-names-clothing.md)).
- Имя игрока следует за героем, за которого идёт игра, и у каждого героя своя биография. Имена с ошибкой распознавания сверяются с известными ([ADR-VIC-103](nested/ADR-VIC-103-misheard-names.md)).
- Реплики, переписанные в манеру речи персонажа, русские формы имён и подсказки ответов не используются, если модель оборвала их на пределе токенов. Предел для этих запросов поднят до 1024 токенов, если игрок не менял его в настройках ([ADR-VIC-114](nested/ADR-VIC-114-cut-off-replies.md), [ADR-VIC-120](nested/ADR-VIC-120-cut-names-suggestions.md)).
- Русские строки панели не отправляются платному переводчику ([ADR-VIC-88](nested/ADR-VIC-88-dashboard-russian-key-button.md)).
- Пока открыто текстовое поле, игра не получает Shift, Ctrl, Alt и пробел, а раскладку переключает плагин ([ADR-VIC-102](nested/ADR-VIC-102-layout-keys-text-box.md)).

### Локальный Whisper

- Закреплена сборка `b5907` с проверкой SHA-256. Между сборками для процессора и видеокарты можно переключаться. Сервер запускается с определением речи и окном `-vp 400` ([ADR-VIC-100](nested/ADR-VIC-100-whisper-install-gpu.md)).
- При драйвере NVIDIA рекомендуется `ggml-large-v3-turbo-q5_0.bin` на видеокарте, без него `ggml-small.bin` на процессоре. Установленную модель меняет только игрок ([ADR-VIC-115](nested/ADR-VIC-115-whisper-model-advice.md), [ADR-VIC-121](nested/ADR-VIC-121-whisper-wizard-advice.md)).

### Настройки, сохранения и панель

- Повреждённый файл настроек или сохранения откладывается в копию, а новые данные пишутся через временный файл ([ADR-VIC-77](nested/ADR-VIC-77-settings-engine-crashes.md), [ADR-VIC-86](nested/ADR-VIC-86-lost-mixed-saves.md)).
- Цепочка сохранений меняется целиком. Ответ модели, начатый в другой цепочке, отбрасывается ([ADR-VIC-93](nested/ADR-VIC-93-voice-mute-leftovers.md), [ADR-VIC-97](nested/ADR-VIC-97-late-replies-mute-rest.md)).
- Громкость голосов ИИ, равная 0, выключает их звук (те же решения).
- Люсия и Джейсон не становятся постоянными персонажами с придуманной биографией. Уже переименованному герою имя возвращается при загрузке ([ADR-VIC-108](nested/ADR-VIC-108-story-lead-identity.md)).
- Панель отправляет только изменённые поля и не стирает набираемое. Мастер настройки не меняет того, чего игрок не выбирал ([ADR-VIC-91](nested/ADR-VIC-91-dashboard-saves-refreshes.md), [ADR-VIC-95](nested/ADR-VIC-95-dashboard-wizard-voices.md)).
- Персонажу до 18 лет нельзя надеть бельё, купальник или откровенный наряд и нельзя снять вещь, если тело останется неприкрытым. Целый наряд, в том числе заданный работой, на него не надевается. Наряд роли, сохранённый отдельными вещами, надевается, если эти вещи проходят проверку по возрасту. Неизвестный возраст считается возрастом до 18 лет ([ADR-VIC-87](nested/ADR-VIC-87-russian-orders-sums.md), [ADR-VIC-92](nested/ADR-VIC-92-minor-outfits-russian-names.md)).

### Поездки и разговоры

- Поездка по общему слову ведёт к ближайшему месту этого вида. Защищённый игрой водитель отказывает сразу и называет причину ([ADR-VIC-104](nested/ADR-VIC-104-rides-nearest-beach.md)).
- Визиты, поездки и тексты персонажей не записывают того, чего не было ([ADR-VIC-78](nested/ADR-VIC-78-rides-visits-texts.md)).
- Лишние запросы к модели и повторные уведомления убраны, а поиск места идёт за один проход ([ADR-VIC-79](nested/ADR-VIC-79-notices-lookups.md)).
- Звонки и реплики под нос не отбрасываются как эхо ([ADR-VIC-89](nested/ADR-VIC-89-calls-dropped-as-echo.md)).

### Спутники

- Приказ идти следом, конец драки и перенос к игроку завершают ожидание ([ADR-VIC-110](nested/ADR-VIC-110-follow-after-wait.md), [ADR-VIC-111](nested/ADR-VIC-111-waiting-record.md)).
- Спутник убирает оружие после боя и по просьбе ([ADR-VIC-116](nested/ADR-VIC-116-companions-holster-guns.md)).
- В ответ на приказ стрелять спутнику не предлагается бросить оружие. Спутник по-прежнему сам решает, нападать или отказаться. Прицел с перерывами короче секунды считается одним ([ADR-VIC-128](nested/ADR-VIC-128-companion-guns-aim.md)).
- Форк не выдаёт спутникам оружия.
- Поручение, которое не продвигается 10 секунд или длится 180 секунд, заканчивается, и спутник возвращается ([ADR-VIC-125](nested/ADR-VIC-125-stuck-errand.md)).
- Если спутник слишком далеко и не слышит, игрок видит сообщение ([ADR-VIC-122](nested/ADR-VIC-122-unheard-companion.md)).
- Если у спутника пропала часть тела, комплект одежды не надевается, пока тело не восстановлено. Если обычная починка не помогает, создаётся свежая копия спутника в прежней одежде. Если эта одежда снова снимает часть тела, создаётся вторая копия в одежде первого облика. После починки сохранённым комплектом становится то, что надето на спутнике. Попыток не больше трёх, после них комплект проверяется как обычно ([ADR-VIC-129](nested/ADR-VIC-129-kept-outfit-body.md)).

### Слияние upstream 2.2.3

Upstream на `340db84` слит настоящим коммитом слияния `7d45d68` в [#127](https://github.com/PvtKaefsky/ViceNET/pull/127). Берётся код upstream, а изменение форка остаётся поверх него, только если оно не устарело и не мешает upstream.

Удалены устаревшие изменения форка. Все они исправляли одно и то же: слово `ago` дважды в тексте о возрасте события. Upstream исправил это сам.

| Файл | Что осталось от форка |
| --- | --- |
| `companion/awareness.go`, `companion/plugin_intel.go` | ничего, файлы совпадают с upstream |
| `companion/actions.go`, `companion/bizevents.go`, `companion/phone.go`, `companion/plugin_fightsum.go`, `companion/intel_crime.go` | остальные изменения форка |

- То же исправление сохранено в `companion/ordeal.go`, `companion/plugin_kidnap.go` и `companion/web/index.html`: в upstream его там нет.
- Ни одна возможность форка не удалена. Изменений форка, которые мешают upstream, не нашлось.
- Конфликты возникли в четырёх местах. В `companion/intel_crime.go` (два места) взят код upstream. В `companion/dialogue.go` и в `giveReply` из `plugin/src/vicenet.cpp` сохранены обе стороны.
- Новые настройки и настроения из upstream получили русский текст.

### Проверки и документация

- A/B-проба состоит из 13 проверок, среди них новые для сохранений, настроек панели, русской речи, русских приказов, телефона и плагина ([ADR-VIC-98](nested/ADR-VIC-98-audit-probe-checks.md)).
- Требования записаны до кода в [requirements.md](../../requirements.md) ([ADR-VIC-72](nested/ADR-VIC-72-audit-fixes-spec.md), [ADR-VIC-85](nested/ADR-VIC-85-dashboard-fixes-spec.md)), остальные документы обновлены отдельно ([ADR-VIC-99](nested/ADR-VIC-99-audit-fixes-docs.md)).
- Своего решения не имеют pull request с одними тестами [#96](https://github.com/PvtKaefsky/ViceNET/pull/96), [#118](https://github.com/PvtKaefsky/ViceNET/pull/118), [#124](https://github.com/PvtKaefsky/ViceNET/pull/124) и [#126](https://github.com/PvtKaefsky/ViceNET/pull/126), слияние [#127](https://github.com/PvtKaefsky/ViceNET/pull/127) и [#130](https://github.com/PvtKaefsky/ViceNET/pull/130), который увеличил предел времени проверки в пробе до 1200 секунд.

## Последствия

- После слияния в `main` форк получает версию upstream 2.2.3.
- От upstream на `340db84` отличаются 135 его файлов. Все они перечислены в [fork.md](../../fork.md), и каждый может дать конфликт при следующем слиянии.
- Мод, который регистрирует действие с адресом обратного вызова на другом компьютере, получает ответ HTTP 400. Файлов действий, которые `PvtKaefsky` кладёт вручную, это не касается.
- Начиная с upstream 2.2.3 оружие, которое спутник отдаёт игроку, попадает в инвентарь.
- Распознавание на видеокарте занимает около 1,1 ГБ видеопамяти.
- Спутники, которые сами вступают в разговор, и новые реплики о настроении из upstream добавляют платные запросы к модели.
- Три находки аудита не исправлены: неиспользуемый и повторяющийся код upstream в компаньоне и на панели. На работу он не влияет, а удаление добавило бы конфликты при слияниях.

## Альтернативы

| Вариант | Итог | Основание |
| --- | --- | --- |
| Один сводный pull request из вложенных | принят | Части меняют общие `docs/fork.md` и `docs/requirements.md` и зависят друг от друга |
| Отдельный pull request в `main` на каждую тему | отклонён | Конфликты в общих документах, и исправления зависят друг от друга |
| Исправлять прямо в файлах upstream, без файлов форка | отклонён | Конфликты при каждом слиянии upstream |
| Забрать upstream 2.2.3 кнопкой **Sync fork** после слияния #70 | отклонён | Конфликты нужно было разрешить внутри этого изменения |
| Не выгружать анимации, модели машин и столкновения после использования из-за риска сбоя | отклонён | Заменено решением проверить выгрузку в игре. Она лежит в отдельном коммите `9e1300f`, который можно отменить |
| Автоматически переводить Whisper на видеокарту или другую модель | отклонён | Модель и сборку выбирает игрок ([ADR-VIC-115](nested/ADR-VIC-115-whisper-model-advice.md)) |
| Спутник всегда нападает по приказу | отклонён | Решение остаётся за спутником ([ADR-VIC-128](nested/ADR-VIC-128-companion-guns-aim.md)) |
| Форк выдаёт спутникам постоянное оружие | отклонён | У двух спутников оружие появилось через две секунды после найма, хотя ViceNET его не выдавал. Вероятно, его даёт игра, но это не установлено ([#117](https://github.com/PvtKaefsky/ViceNET/issues/117)) |
| Добавить в список мест пляж рядом с Carousell Hill | отклонён | Поездка к ближайшему известному пляжу признана приемлемой, а другой пляж не назван. Рядом с Carousell Hill в списке ViceNET нет пляжа, поэтому поездка оттуда ведёт на другой конец карты ([ADR-VIC-104](nested/ADR-VIC-104-rides-nearest-beach.md)) |
| Приказы второму герою, Люсии или Джейсону | отложен | Отдельное изменение после #70: игра защищает героев сюжета, и приказы могут помешать миссиям |

## Изменения в ходе работы

| Изменение | Что оно поменяло в решении |
| --- | --- |
| Добавлено слияние upstream с разрешением конфликтов | Версия 2.2.3 входит в это изменение |
| Уточнено правило слияния: возвращаются только изменения форка, которые не устарели и не мешают upstream | Исправление `ago` удалено в семи файлах |
| В тестовой сборке `5c3e4b9` русский текст на телефоне показывался знаками `?` | Добавлена картинка с русскими буквами |
| В той же сборке нашлись ошибки имени игрока, клавиш раскладки, поездки к пляжу и контакта после названного номера | Добавлены ADR-VIC-102, 103, 104 и 109 |
| В той же сборке нашлись ошибки в разговорах и у спутников: оборванные реплики, пропавшее тело, ожидание, оружие, застревание. Люсия получила имя «Nina» | Добавлены ADR-VIC-108, 110, 111, 114, 116, 120, 122, 125, 128 и 129 |
| Shift, Ctrl, Alt и пробел в текстовом поле больше не доходят до игры | ADR-VIC-102 заменяет правило о клавишах из ADR-VIC-74 |

## Итоги

| Результат | Подтверждение | Источник |
| --- | --- | --- |
| Телефон открывается по значку | Проверено `PvtKaefsky` в игре 2026-12-22 на сборке `5c3e4b9` | Сообщение `PvtKaefsky` от 10:14 UTC |
| Слияние с upstream 2.2.3 собирается и проходит тесты | На `df1a25c`: `bash build.sh`, `go test -race ./...`, проверка плагина, четыре набора тестов панели и 13 из 13 проверок `probe/checks.sh` | [#127](https://github.com/PvtKaefsky/ViceNET/pull/127) |
| Последние две части работают вместе | Пробное слияние [#128](https://github.com/PvtKaefsky/ViceNET/pull/128) и [#129](https://github.com/PvtKaefsky/ViceNET/pull/129): `go vet`, `go test` и `go test -race` завершились с кодом 0 | `reports/check-pr-128-129-together.md` в файлах проекта |
| На видеокарте распознавание быстрее и в русской речи меньше ошибок. Модель `small` на процессоре быстрее прежней, но не точнее | Замеры в разделе «Проверка» | [ADR-VIC-100](nested/ADR-VIC-100-whisper-install-gpu.md) |

## Проверка

Whisper измерен 2026-12-22 на компьютере `PvtKaefsky`: i5-14600KF, RTX 5070 12 ГБ, драйвер 621.47, Windows 11, записи FLEURS, один проход, 8 потоков. В каждой ячейке сначала русский, затем английский. Прежняя сборка работала на процессоре без новых флагов, `b5907` работает с `--vad -vp 400`.

| Сборка и модель | Записей | Время на запись в игре | Время, игра закрыта | Ошибки в словах |
| --- | --- | --- | --- | --- |
| Прежняя, turbo-q5_0, процессор | 15 | 11,97 / 12,07 с | 6,92 / 7,03 с | 11,1 / 5,2 % |
| `b5907`, turbo-q5_0, видеокарта | 50 | 0,90 / 0,59 с | 0,16 / 0,12 с | 3,9 / 4,6 % |
| `b5907`, small, процессор | 15 | 2,71 / 2,55 с | не измерено | 11,1 / 6,5 % |

- Доли ошибок на 15 и на 50 записях напрямую сравнивать нельзя. На тех же 15 записях при закрытой игре `b5907` на видеокарте без новых флагов дала 3,4 / 5,2 % ошибок против 11,1 / 5,2 % у прежней сборки.
- На 10 тихих записях каждого языка turbo-q5_0 без определения речи вернула слова в 10 русских и 5 английских случаях, с `--vad` ни в одном.

Другие замеры с условиями приведены в [ADR-VIC-79](nested/ADR-VIC-79-notices-lookups.md) (поиск места), [ADR-VIC-77](nested/ADR-VIC-77-settings-engine-crashes.md) (копия настроек) и [ADR-VIC-88](nested/ADR-VIC-88-dashboard-russian-key-button.md) (запросы панели).

## Риски и непроверенное

В описании [#70](https://github.com/PvtKaefsky/ViceNET/pull/70) указано, выполнены ли A/B-проба в Docker и тест `Test_DASH_3_ResizeFreesFonts` на Windows и с каким результатом.

Не проверено:

- Исправления после сборки `5c3e4b9` в игре: буквы на экране телефона, клавиши раскладки, поездки, контакты, спутники, установка Whisper и новое из upstream 2.2.3.
- Скрипт установки Whisper в Windows PowerShell 5.1. Он запускался только в PowerShell 7.4 на Linux.
- Частота кадров при распознавании на видеокарте и нехватка видеопамяти. В игре оставалось от 550 до 600 МиБ свободной видеопамяти.

Известные риски:

- Плагин во время игры выгружает анимации, модели машин и столкновения, которые больше не нужны. Это может привести к сбою игры. Отменяется коммитом, обратным `9e1300f`.
- Не установлено, почему не появляется собственное окно `ViceNet.exe`. Журнал теперь называет причину.
- Не установлено, какая вещь сняла тело со спутника.

Осталось без исправления:

- `maskUnknownNames` из upstream вставляет английские слова в русскую реплику и пропускает имена, написанные кириллицей.
- Ремарки без звёздочек и слова об оружии самого игрока распознаются только по-английски.
- Запрос модов `POST /api/v1/actors/{id}/follow` не завершает ожидание спутника.
- `bonds.json` и `given_parts.json` из upstream сохраняются без защиты от повреждения.
- Связь, заданная человеку до того, как он стал постоянным, остаётся под старым ключом.
- После выгрузки плагина в таблице игры остаётся указатель на функцию ViceNET, которая показывает оружие на спине.
- `pedLabel` в `companion/events.go` читает общие данные без блокировки, а `addHistory` и `bumpRelation` не проверяют цепочку сохранений.
- Описания сцен и строки событий на панели отправляются платному переводчику.
- Уже сохранённые неверные расшифровки реплик не исправляются.

## Развёртывание

1. `PvtKaefsky` сливает [#70](https://github.com/PvtKaefsky/ViceNET/pull/70) в `main`. До этого кнопку **Sync fork** нажимать не нужно: слияние с upstream уже входит в #70.
2. `PvtKaefsky` закрывает игру и ViceNET и копирует папку `C:\Vodka\plugins\ViceNet\saves`.
3. `PvtKaefsky` запускает `install.bat` из новой сборки.
4. Для распознавания на видеокарте `PvtKaefsky` выбирает на странице Whisper отмеченную модель и сборку для видеокарты. Сборка занимает около 735 МБ.
5. `PvtKaefsky` проходит проверки в игре из `reports/change-6-in-game-checks.md` в файлах проекта.

## Дочерние решения

| Решение | Pull request | О чём |
| --- | --- | --- |
| [ADR-VIC-72](nested/ADR-VIC-72-audit-fixes-spec.md) | [#72](https://github.com/PvtKaefsky/ViceNET/pull/72) | Требования к исправлениям по итогам аудита |
| [ADR-VIC-73](nested/ADR-VIC-73-phone-hint-overlay-log.md) | [#73](https://github.com/PvtKaefsky/ViceNET/pull/73) | Подсказка о телефоне и причина скрытия окна ViceNet |
| [ADR-VIC-74](nested/ADR-VIC-74-phone-tile-plugin.md) | [#74](https://github.com/PvtKaefsky/ViceNET/pull/74) | Телефон открывается по значку, плагин исправлен по итогам аудита |
| [ADR-VIC-75](nested/ADR-VIC-75-russian-dialogue-names.md) | [#75](https://github.com/PvtKaefsky/ViceNET/pull/75) | Русские имена, ремарки и ход диалогов |
| [ADR-VIC-76](nested/ADR-VIC-76-russian-speech-voices.md) | [#76](https://github.com/PvtKaefsky/ViceNET/pull/76) | Распознавание игровых реплик и русские голоса |
| [ADR-VIC-77](nested/ADR-VIC-77-settings-engine-crashes.md) | [#77](https://github.com/PvtKaefsky/ViceNET/pull/77) | Сохранность настроек и устойчивость движка |
| [ADR-VIC-78](nested/ADR-VIC-78-rides-visits-texts.md) | [#78](https://github.com/PvtKaefsky/ViceNET/pull/78) | Поездки, визиты, события и тексты персонажей |
| [ADR-VIC-79](nested/ADR-VIC-79-notices-lookups.md) | [#79](https://github.com/PvtKaefsky/ViceNET/pull/79) | Уведомления, поиск мест и слов в компаньоне |
| [ADR-VIC-85](nested/ADR-VIC-85-dashboard-fixes-spec.md) | [#85](https://github.com/PvtKaefsky/ViceNET/pull/85) | Требования к исправлениям панели |
| [ADR-VIC-86](nested/ADR-VIC-86-lost-mixed-saves.md) | [#86](https://github.com/PvtKaefsky/ViceNET/pull/86) | Сохранения не теряются и не смешиваются, воспоминания находятся по-русски |
| [ADR-VIC-87](nested/ADR-VIC-87-russian-orders-sums.md) | [#87](https://github.com/PvtKaefsky/ViceNET/pull/87) | Русские распоряжения, суммы, время и имена и одежда персонажей до 18 лет |
| [ADR-VIC-88](nested/ADR-VIC-88-dashboard-russian-key-button.md) | [#88](https://github.com/PvtKaefsky/ViceNET/pull/88) | Русский текст панели и ожидание кнопки клавиши |
| [ADR-VIC-89](nested/ADR-VIC-89-calls-dropped-as-echo.md) | [#89](https://github.com/PvtKaefsky/ViceNET/pull/89) | Звонки и реплики под нос вне проверки на эхо |
| [ADR-VIC-90](nested/ADR-VIC-90-remember-texts-meetings.md) | [#90](https://github.com/PvtKaefsky/ViceNET/pull/90) | Сообщения, встречи и договорённости в недавних событиях |
| [ADR-VIC-91](nested/ADR-VIC-91-dashboard-saves-refreshes.md) | [#91](https://github.com/PvtKaefsky/ViceNET/pull/91) | Сохранение и обновление страниц панели |
| [ADR-VIC-92](nested/ADR-VIC-92-minor-outfits-russian-names.md) | [#92](https://github.com/PvtKaefsky/ViceNET/pull/92) | Рабочий наряд персонажей до 18 лет и русские имена в приказах |
| [ADR-VIC-93](nested/ADR-VIC-93-voice-mute-leftovers.md) | [#93](https://github.com/PvtKaefsky/ViceNET/pull/93) | Выключенный звук голосов и оставшиеся ошибки |
| [ADR-VIC-94](nested/ADR-VIC-94-russian-names-clothing.md) | [#94](https://github.com/PvtKaefsky/ViceNET/pull/94) | Русские имена в просьбах об одежде и прозвищах |
| [ADR-VIC-95](nested/ADR-VIC-95-dashboard-wizard-voices.md) | [#95](https://github.com/PvtKaefsky/ViceNET/pull/95) | Мастер настройки, голоса, знания и телефон на панели |
| [ADR-VIC-97](nested/ADR-VIC-97-late-replies-mute-rest.md) | [#97](https://github.com/PvtKaefsky/ViceNET/pull/97) | Запоздавшие ответы, тишина и отменённые поездки |
| [ADR-VIC-98](nested/ADR-VIC-98-audit-probe-checks.md) | [#98](https://github.com/PvtKaefsky/ViceNET/pull/98) | Проверки A/B-пробы для исправлений аудита |
| [ADR-VIC-99](nested/ADR-VIC-99-audit-fixes-docs.md) | [#99](https://github.com/PvtKaefsky/ViceNET/pull/99) | Документация исправлений аудита |
| [ADR-VIC-100](nested/ADR-VIC-100-whisper-install-gpu.md) | [#100](https://github.com/PvtKaefsky/ViceNET/pull/100) | Установка локального Whisper и запуск на видеокарте |
| [ADR-VIC-101](nested/ADR-VIC-101-phone-tile-cyrillic.md) | [#101](https://github.com/PvtKaefsky/ViceNET/pull/101) | Русские буквы на собственном экране телефона |
| [ADR-VIC-102](nested/ADR-VIC-102-layout-keys-text-box.md) | [#102](https://github.com/PvtKaefsky/ViceNET/pull/102) | Клавиши раскладки остаются в текстовом поле |
| [ADR-VIC-103](nested/ADR-VIC-103-misheard-names.md) | [#103](https://github.com/PvtKaefsky/ViceNET/pull/103) | Имя и биография героя, имена с ошибкой распознавания |
| [ADR-VIC-104](nested/ADR-VIC-104-rides-nearest-beach.md) | [#104](https://github.com/PvtKaefsky/ViceNET/pull/104) | Поездки, ближайшее место и слушатель реплики в машине |
| [ADR-VIC-108](nested/ADR-VIC-108-story-lead-identity.md) | [#108](https://github.com/PvtKaefsky/ViceNET/pull/108) | Люсия и Джейсон остаются собой |
| [ADR-VIC-109](nested/ADR-VIC-109-spoken-phone-numbers.md) | [#109](https://github.com/PvtKaefsky/ViceNET/pull/109) | Контакт в телефоне после названного вслух номера |
| [ADR-VIC-110](nested/ADR-VIC-110-follow-after-wait.md) | [#110](https://github.com/PvtKaefsky/ViceNET/pull/110) | Спутник снова идёт за игроком после ожидания |
| [ADR-VIC-111](nested/ADR-VIC-111-waiting-record.md) | [#111](https://github.com/PvtKaefsky/ViceNET/pull/111) | Отметка об ожидании совпадает с игрой после драки и переноса к игроку |
| [ADR-VIC-114](nested/ADR-VIC-114-cut-off-replies.md) | [#114](https://github.com/PvtKaefsky/ViceNET/pull/114) | Реплики, оборванные при переводе в манеру речи |
| [ADR-VIC-115](nested/ADR-VIC-115-whisper-model-advice.md) | [#115](https://github.com/PvtKaefsky/ViceNET/pull/115) | Рекомендация модели на странице Whisper |
| [ADR-VIC-116](nested/ADR-VIC-116-companions-holster-guns.md) | [#116](https://github.com/PvtKaefsky/ViceNET/pull/116) | Спутники убирают оружие |
| [ADR-VIC-120](nested/ADR-VIC-120-cut-names-suggestions.md) | [#120](https://github.com/PvtKaefsky/ViceNET/pull/120) | Имена и подсказки ответов, оборванные на пределе токенов |
| [ADR-VIC-121](nested/ADR-VIC-121-whisper-wizard-advice.md) | [#121](https://github.com/PvtKaefsky/ViceNET/pull/121) | Рекомендация модели в мастере настройки |
| [ADR-VIC-122](nested/ADR-VIC-122-unheard-companion.md) | [#122](https://github.com/PvtKaefsky/ViceNET/pull/122) | Спутник, которого зовут издалека, и сообщение о том, что он не слышит |
| [ADR-VIC-125](nested/ADR-VIC-125-stuck-errand.md) | [#125](https://github.com/PvtKaefsky/ViceNET/pull/125) | Поручение, которое не удаётся выполнить, заканчивается само |
| [ADR-VIC-128](nested/ADR-VIC-128-companion-guns-aim.md) | [#128](https://github.com/PvtKaefsky/ViceNET/pull/128) | Спутник не бросает оружие по приказу стрелять, а прицел с перерывами замечают |
| [ADR-VIC-129](nested/ADR-VIC-129-kept-outfit-body.md) | [#129](https://github.com/PvtKaefsky/ViceNET/pull/129) | Спутник без тела восстанавливается, а испортивший его комплект больше не надевается |
| [ADR-VIC-134](nested/ADR-VIC-134-lead-memory-names.md) | [#134](https://github.com/PvtKaefsky/ViceNET/pull/134) | Записи под придуманным именем возвращаются герою |
| [ADR-VIC-137](nested/ADR-VIC-137-phone-suggestions-russian.md) | [#137](https://github.com/PvtKaefsky/ViceNET/pull/137) | Выбранный ответ виден на телефоне, предлагаемые ответы ждут собеседника, подсказка по кнопкам и записи о событиях на русском |
| [ADR-VIC-138](nested/ADR-VIC-138-companions-wait-when-told.md) | [#138](https://github.com/PvtKaefsky/ViceNET/pull/138) | Спутник остаётся ждать, когда согласился на словах |
| [ADR-VIC-140](nested/ADR-VIC-140-number-request-forms.md) | [#140](https://github.com/PvtKaefsky/ViceNET/pull/140) | Просьба о номере узнаётся и с лишними словами рядом, и контакт сохраняется |

## Связанные решения

- [ADR-VIC-58](../ADR-VIC-58-sync-upstream-2193/ADR-VIC-58-sync-upstream-2193.md): предыдущее слияние upstream
- [ADR-VIC-49](../ADR-VIC-49-vise-load-russian-names/ADR-VIC-49-vise-load-russian-names.md): загрузка скрипта приложений на VISE и русские имена
- [ADR-VIC-32](../ADR-VIC-32-russian-followup/ADR-VIC-32-russian-followup.md): телефон под контроллер и русский текст в полный размер
- [ADR-VIC-15](../ADR-VIC-15-russian-ui-controller-bindings/ADR-VIC-15-russian-ui-controller-bindings.md): русский интерфейс
