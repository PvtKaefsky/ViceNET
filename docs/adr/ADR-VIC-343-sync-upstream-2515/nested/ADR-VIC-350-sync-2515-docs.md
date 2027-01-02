# ADR-VIC-350: документы форка после синхронизации с upstream 2.5.15

- Статус: На рассмотрении
- Дата: 2027-01-02
- Pull request: [#350](https://github.com/PvtKaefsky/ViceNET/pull/350)
- Задачи: #340
- Ответственный: `PvtKaefsky`
- Родительское решение: [ADR-VIC-343](../ADR-VIC-343-sync-upstream-2515.md)

## Контекст

- Синхронизация с upstream 2.5.15 (`77435cc`) разделена на части, а `docs/fork.md`, `docs/glossary.md` и `docs/architecture.md` меняет одна часть после их слияния.
- После слияния `companion/hub.go` совпадает с upstream, а изменения форка в `companion/companionmenu.go`, `companion/vanilla.go`, `companion/voices.go`, `companion/web/index.html` и `plugin/src/companionmenu.h` стали другими ([ADR-VIC-345](ADR-VIC-345-sync-2515-merge.md)).
- Синхронизация добавила файл форка `companion/fork_native_speech.go` ([ADR-VIC-346](ADR-VIC-346-russian-speech-meaning.md)) и проверки пробы `line-meaning` и `dashboard-texts` ([ADR-VIC-349](ADR-VIC-349-sync-2515-probe.md)).

## Ограничения

- Таблица изменённых файлов upstream в `docs/fork.md` содержит те и только те файлы, которые есть на `77435cc` и отличаются в ветке синхронизации.

## Решение

- Строка `companion/hub.go` удалена из таблицы.
- Строки `companion/companionmenu.go`, `companion/vanilla.go`, `companion/voices.go`, `companion/web/index.html` и `plugin/src/companionmenu.h` ссылаются на ADR-VIC-345. Строка `plugin/src/vicenet.cpp` не меняется, потому что изменения форка в этом файле остались прежними.
- Ограничения, которые части синхронизации нашли и не исправили, записаны в разделе `Known limits` файла `docs/fork.md`. Ограничения поведения в игре, найденные только чтением кода, помечены как не виденные в игре.
- `docs/glossary.md` определяет термины native speech recognition и line meaning.
- `docs/architecture.md` показывает, как слова реплики игры попадают из плагина в компаньон и где выбираются намерение и темы реплики.

## Последствия

- По `docs/fork.md` видно, какие файлы upstream изменены в форке, какими решениями это объясняется и чем ограничено поведение 2.5.15 в форке.

## Проверка

Метрика: число строк таблицы в `docs/fork.md` против числа файлов, которые есть на `77435cc` и отличаются в дереве. Файлы даёт `git diff --no-renames --name-status 77435cc <дерево>` без строк со статусом `A`.

| Дерево | Строк в таблице | Отличающихся файлов |
| --- | --- | --- |
| `faca063`, ветка синхронизации до этой части | 181 | 180 |
| `f0cc8f2`, коммит документов этой части | 180 | 180 |

На `f0cc8f2` пути в таблице и пути отличающихся файлов совпадают.

Все 65 проверок `probe/checks.sh`, включая `quickstart`, прошли на `f0cc8f2` в Linux без Docker с библиотекой Luau `3d91c9d5`.

## Риски и непроверенное

- Поведение в игре не проверялось: ограничения о репликах игры и о подписи `Marco → you` получены из кода и записей частей.
- Полноту списка ограничений не проверяет ни одна автоматическая проверка. Источники списка: записи ADR-VIC-345, ADR-VIC-346 и ADR-VIC-347, чтение кода, прогоны тестов и задача #348.
