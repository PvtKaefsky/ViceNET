# ADR-VIC-41: документация русского продолжения в странице форка, архитектуре и глоссарии

- Статус: На рассмотрении
- Дата: 2026-12-20
- Pull request: [#41](https://github.com/PvtKaefsky/ViceNET/pull/41)
- Задачи: #26, #27, #28, #29, #30, #31, #34
- Ответственный: `PvtKaefsky`
- Родительское решение: [ADR-VIC-32](../ADR-VIC-32-russian-followup.md)

## Контекст

- Части сводного изменения [ADR-VIC-32](../ADR-VIC-32-russian-followup.md) слиты в `release/russian-followup`: спецификация ([#33](https://github.com/PvtKaefsky/ViceNET/pull/33), [#38](https://github.com/PvtKaefsky/ViceNET/pull/38)), коды PS и тачпада ([#35](https://github.com/PvtKaefsky/ViceNET/pull/35)), восстановление выборов ([#36](https://github.com/PvtKaefsky/ViceNET/pull/36)), плагин ([#37](https://github.com/PvtKaefsky/ViceNET/pull/37)), компаньон и телефон ([#39](https://github.com/PvtKaefsky/ViceNET/pull/39)) и проверки пробы ([#40](https://github.com/PvtKaefsky/ViceNET/pull/40)).
- `CLAUDE.md` требует, чтобы каждый файл upstream, который меняет форк, был в `docs/fork.md` вместе с решением, объясняющим изменение. `git diff origin/main...release/russian-followup` показывает 14 таких файлов. Шесть из них (`config.go`, `meetblips.go`, `npcmanage.go`, `phone.go`, `phoneapp.go`, `phonegroupsui.go` в `companion/`) в таблице не было.
- `docs/fork.md` утверждал, что подсказка `TALK - NAME` остаётся в ASCII, что кнопку PS и тачпад нельзя назначить и что русский текст рисуется встроенным шрифтом VISE. Сценарий TEXT-8, сценарии PAD-15 и PAD-16 и раздел о шрифте в `docs/requirements.md` задают другое поведение.
- Известные ограничения сводного изменения записаны в [ADR-VIC-37](ADR-VIC-37-russian-plugin-font-pause.md), [ADR-VIC-39](ADR-VIC-39-russian-companion-phone-pad.md) и `docs/requirements.md`.

## Ограничения

- Эта часть меняет только `docs/fork.md`, `docs/architecture.md` и `docs/glossary.md`.
- `CHANGELOG.md`, `README.md` и версии upstream форк не меняет (`CLAUDE.md`), поэтому заметка о VISE 0.9.1 стоит только в `docs/fork.md`.
- `docs/requirements.md`, код и созданные `build.sh` файлы `docs/ACTIONS.md`, `docs/TRIGGERS.md` и `docs/API.md` не меняются.

## Решение

- В `docs/fork.md` добавлены строки шести новых файлов upstream. Строки `game.go`, `gameui.go`, `nativeui.go`, `phoneui.go`, `ui.go`, `web/index.html`, `web.go` и `plugin/src/vicenet.cpp` описывают новые изменения и ссылаются на ADR-VIC-36, ADR-VIC-37 или ADR-VIC-39.
- Таблица структуры получила файлы форка: `fork_choices.go`, `fork_phonepad.go`, `fork_suggest.go`, `fork_dictate.go`, `companion/web/fork_i18n_ext.js`, `plugin/src/fork_cmap.h`, `plugin/tests/` и `tests/fork_dashboard_i18n.js`.
- Раздел «Usage» называет команды headless-проверки панели и проверки перекодировки шрифта. `build.sh` ни одну из них не запускает.
- Известные ограничения: строка о шрифте HUD заменена ограничениями перекодировки, строки о PS и тачпаде и о сбросе меток речи после 512 меток удалены, строка о подсказке `TALK` переписана. Добавлены строки о VISE 0.9.1 для строки меню паузы, о переводе воспоминаний и биографий только для показа, об английском тексте справки API, о букве Latin-1 в строке с кириллицей, о скрипте приложений больше 64 000 байт и об открытых дефектах частей.
- «How it works» в `docs/fork.md` и связи компонентов в `docs/architecture.md` называют данные, которые уходят поставщикам: роль `meta` получает контекст переписки для подсказок, поставщик распознавания речи получает звук диктовки и подсказки имён.
- `docs/architecture.md` получил связи и правила для шаблонов, восстановления выборов, шрифта `vicenet_ru.ttf`, `PAUSELABEL`, `KITWORDS`, `vicenet_page`, `PHONECTL`, подсказок, диктовки и маски из 18 бит.
- `docs/glossary.md` получил термины: шаблон перевода, метка речи, шрифт перекодировки, перекодированная строка, восстановление выбора, предложенный ответ, диктовка, `PAUSELABEL`, `KITWORDS`, `vicenet_page` и `PHONECTL`. Определения сочетания кнопок и запасного шрифта HUD исправлены.

## Последствия

- Документация больше не противоречит `docs/requirements.md` в подсказке `TALK`, кодах PS и тачпада и шрифте.

## Риски и непроверенное

- Ограничения «`memory()` падает на новой папке данных», «`TestRolesAndMigration` не проходит с `-count=2`» и «VISE 0.9.0 не вызывает выбор строки меню паузы (VISE #357)» в этой части не перепроверялись.
