# ADR-VIC-54: документация загрузки Luau на VISE, кириллических имён и причин пропуска игровых реплик

- Статус: На рассмотрении
- Дата: 2026-12-20
- Pull request: [#54](https://github.com/PvtKaefsky/ViceNET/pull/54)
- Задачи: #45, #46, #47, #48
- Ответственный: `PvtKaefsky`
- Родительское решение: [ADR-VIC-49](../ADR-VIC-49-vise-load-russian-names.md)

## Контекст

- Части сводного изменения [ADR-VIC-49](../ADR-VIC-49-vise-load-russian-names.md) слиты в `release/vise-load-russian-names`: спецификация ([#50](https://github.com/PvtKaefsky/ViceNET/pull/50)), плагин ([#51](https://github.com/PvtKaefsky/ViceNET/pull/51)), проверка пробы `luau-load` ([#52](https://github.com/PvtKaefsky/ViceNET/pull/52)) и компаньон ([#53](https://github.com/PvtKaefsky/ViceNET/pull/53)).
- `CLAUDE.md` требует, чтобы каждый файл upstream, который меняет форк, стоял в `docs/fork.md` вместе с решением, объясняющим изменение. `git diff --name-only 3e07390 ce1a2d4` показывает шесть таких файлов: `plugin/src/vicenet.cpp` и `companion/ui.go`, которые в таблице уже были, и `companion/convo.go`, `companion/overlay_windows.go`, `companion/vanilla.go`, `companion/voices.go`, которых не было.
- Новые файлы форка, `companion/fork_names.go`, `companion/fork_ovruns.go`, `probe/luau_load.sh`, `probe/luau_load.cpp`, `probe/luau_scripts.py`, `plugin/tests/fork_luau_load_test.sh` и `plugin/tests/fork_vicenet_apps_test.luau`, в таблице структуры `docs/fork.md` отсутствовали.
- Термины, которые `docs/requirements.md` вводит для этих частей, в `docs/glossary.md` отсутствовали.
- Ограничения частей записаны в [ADR-VIC-51](ADR-VIC-51-vise-utf8-name-runs.md), [ADR-VIC-52](ADR-VIC-52-luau-load-probe.md) и [ADR-VIC-53](ADR-VIC-53-subtitle-names-placeholders.md).

## Ограничения

- Эта часть меняет только `docs/fork.md`, `docs/architecture.md`, `docs/glossary.md` и `docs/README.md`.
- `CHANGELOG.md`, `README.md` и версии upstream форк не меняет (`CLAUDE.md`).
- Код, `probe/`, `docs/requirements.md` и другие ADR не меняются.

## Решение

- В таблицу файлов upstream в `docs/fork.md` добавлены строки `convo.go`, `overlay_windows.go`, `vanilla.go` и `voices.go` со ссылкой на ADR-VIC-53. Строка `ui.go` дополнена подписью говорящего и частью с именем со ссылкой на ADR-VIC-53, строка `vicenet.cpp` дополнена картой кириллицы, `fit` и `tail` без библиотеки `utf8` и частью с именем в Luau HUD со ссылкой на ADR-VIC-51.
- Таблица структуры получила семь новых файлов форка.
- Раздел «Usage» описывает запуск `luau-load`, что ему нужно (`LUAU_DIR`, Luau на коммите `3d91c9d5c280c95bfc4be63aac46012cf861d394`, образ пробы) и 13 причин в строке `game line not written down`.
- «How it works» называет данные, которые уходят роли `meta`: имя человека, для которого нужна кириллическая форма.
- Известные ограничения: замена имени на панели только в текстовом узле, равном имени; субтитр на экране сохраняет латинское имя после прихода формы; заголовки групп телефона остаются латиницей; обрезка имени значка карты по байтам в плагине; полный текст ошибки распознавания в журнале; записываемая заглушка `vise` и непроверенные ветки с `ui_kit` и `phone_app` в `luau-load`; три точные строки `vicenet.cpp`, которые заменяет самопроверка; 473 вместо 470 ключей в сообщении коммита `cde14df`. Строка о подсказке `TALK` теперь говорит об отображаемом имени.
- `docs/architecture.md` получил связи и правила для автора имён, форм имён, части с именем, причин пропуска игровой реплики и `luau-load`.
- `docs/glossary.md` получил восемь терминов: `written script`, `forbidden global`, `speaker label` (подпись говорящего), `name run` (часть с именем), `display name` (отображаемое имя), `name writer` (автор имён), `name form` (форма имени), `placeholder text` (текст заглушки).
- `docs/README.md`: строка `fork.md` называет разделы использования и известных ограничений.

## Последствия

- Каждый файл upstream, изменённый в сводном изменении, стоит в `docs/fork.md` со своим решением.
- Документация не противоречит `docs/requirements.md` в подсказке `TALK`.

## Риски и непроверенное

- Пять реальных ответов роли `meta` на запрос формы имени не получены: облачная ветка не имеет поставщика модели, и документация их не приводит.
- Ограничения взяты из отчётов частей и кода на `ce1a2d4`, в игре они не проверялись.
