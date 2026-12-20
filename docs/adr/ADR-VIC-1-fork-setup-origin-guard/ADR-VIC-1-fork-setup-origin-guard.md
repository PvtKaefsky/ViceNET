# ADR-VIC-1: настройка форка для работы, совместимой с апстримом, и защита панели от записи с чужих origin

- Статус: На рассмотрении
- Дата: 2026-12-20
- Pull request: [#1](https://github.com/PvtKaefsky/ViceNET/pull/1)
- Задачи: #2, #3
- Ответственный: `PvtKaefsky`

## Постановка задачи

Задача, поставленная `PvtKaefsky` для [#1](https://github.com/PvtKaefsky/ViceNET/pull/1), объединяет две цели.

- Настроить форк так, чтобы его изменения сливались с каждым релизом апстрима `trevaun23/ViceNET` без конфликтов ([#2](https://github.com/PvtKaefsky/ViceNET/issues/2)). Для этого нужны `CLAUDE.md` с правилами форка, главная страница `docs/fork.md`, индекс `docs/README.md`, `docs/architecture.md`, `docs/glossary.md`, спецификация `docs/requirements.md`, A/B-проба в `probe/`, метки в `.github/labels.json` и записи решений в `docs/adr/`.
- Запретить веб-страницам менять настройки компаньона через панель на `127.0.0.1` ([#3](https://github.com/PvtKaefsky/ViceNET/issues/3)). Защита по заголовкам `Host` и `Origin` лежит в `companion/fork_webguard.go` и подключается наименьшим изменением `runWeb` в `companion/web.go`, тесты лежат в `companion/fork_webguard_test.go`.

Границы и известные ограничения задачи:

- Все пути новые, кроме `companion/web.go`. `README.md`, `CHANGELOG.md`, строки версии, `build.sh`, генерируемые файлы в `docs/` и остальные файлы апстрима не меняются.
- Запросы без `Origin` обслуживаются как прежде, чтобы внешние моды продолжали работать.
- Форк сохраняет строку версии апстрима, не публикует релизы и не получает CI.
- Остатки апстрима (пример HelloMenu, расходящиеся копии Living World, «Go 1.22+» в `README.md`) не трогаются.
- Остановка: открытый сводный pull request в `main`, в который слиты pull request всех частей. Сливает его `PvtKaefsky`.

## Контекст

- Ветки `main` форка и апстрима указывают на `11a399ba`. Корневой `README.md` менялся в 51 из 62 коммитов апстрима без слияний ([#2](https://github.com/PvtKaefsky/ViceNET/issues/2)).
- Строка версии стоит в восьми файлах апстрима, и подъём версии по правилам харнесса изменил бы все восемь ([#2](https://github.com/PvtKaefsky/ViceNET/issues/2)). В `build.sh` это строка `VER=2.1.63`.
- Компаньон состоит из одного пакета Go `package main` в `companion/`. Plugin Hub (`registerPlugin` из `init()` в `companion/pluginhub.go`) и другие точки расширения в `init()` позволяют добавить функцию без правки файлов апстрима.
- Сервер панели не проверяет `Origin` и `Host`, а `readJSON` читает тело с `Content-Type: text/plain` как JSON. POST с `Origin: https://attacker.example` на `/api/providers/openrouter` возвращает 200 и записывает чужой `base_url` в `config.json`. Запрос к LLM в `companion/llm.go` отправляет сохранённый ключ на этот адрес ([#3](https://github.com/PvtKaefsky/ViceNET/issues/3)).

## Ограничения

- Обновления апстрима `PvtKaefsky` забирает кнопкой **Sync fork** (раздел «Syncing with upstream» в `CLAUDE.md`). Изменение, из-за которого следующая синхронизация даст конфликт, стоит дороже своей пользы.

## Решение

- Изменение разбито на четыре дочерние части и эту запись. Требования к защите ([ADR-VIC-4](nested/ADR-VIC-4-dashboard-guard-spec.md)) сливаются первыми. Защита ([ADR-VIC-6](nested/ADR-VIC-6-dashboard-origin-guard.md)) зависит от них. Документация и проба ([ADR-VIC-7](nested/ADR-VIC-7-fork-docs-probe.md)) зависят от обеих. Метки ([ADR-VIC-5](nested/ADR-VIC-5-fork-labels.md)) ни от чего не зависят.
- Путь принадлежит апстриму, если он есть в `upstream/main`. Правила, по которым форк меняет такие пути, записаны в `CLAUDE.md`.
- Файл апстрима меняется, только если ни одна точка расширения не решает задачу, и в наименьшем числе строк. Каждый такой файл перечислен в `docs/fork.md` со ссылкой на запись решения. Сейчас это `companion/web.go`, решение [ADR-VIC-6](nested/ADR-VIC-6-dashboard-origin-guard.md).
- Правила защиты панели записаны в `docs/requirements.md` как сценарии GUARD-1…GUARD-5, их обоснование в [ADR-VIC-4](nested/ADR-VIC-4-dashboard-guard-spec.md).
- A/B-проба в `probe/` сравнивает проверки `quickstart`, `spec-trace` и `dashboard-guard`. Последняя проверяет защиту через настоящий сервер.
- Метки форка задаёт `.github/labels.json`, семейство `area` покрывает все каталоги верхнего уровня.

## Последствия

- Синхронизация с апстримом может дать конфликт из-за изменений форка только в строке `runWeb`, которая подключает защиту.
- Сессия, работающая в форке, берёт правила из `CLAUDE.md`.
- Чужая веб-страница больше не может перенаправить запросы к LLM и сохранённый ключ на свой адрес.

## Альтернативы

| Вариант | Итог | Основание |
| --- | --- | --- |
| Главная страница форка в `docs/fork.md`, `README.md` остаётся от апстрима | принят | Значение по умолчанию задачи: `README.md` менялся в 51 из 62 коммитов апстрима |
| Код форка в новых файлах `fork_<name>.go`, идентификаторы Plugin Hub с префиксом `fork_` | принят | Значение по умолчанию задачи: новые файлы не конфликтуют при синхронизации |
| Код форка в файлах апстрима | отклонён | Файлы апстрима меняются почти в каждом релизе, и каждая синхронизация давала бы конфликт |
| `quickstart` читает блок `sh quickstart` из `docs/fork.md` | принят | Значение по умолчанию задачи |
| Защита в `companion/fork_webguard.go`, подключённая наименьшим изменением `runWeb` | принят | Значение по умолчанию задачи |
| Кроме origin самой панели, разрешить `Origin: http://localhost` | принят | Значение по умолчанию задачи: этот origin уже указан в заголовке CORS маршрутов `/api/v1` в `companion/api.go` |
| `Origin: null` считается чужим | принят | Значение по умолчанию задачи |
| `Host` проверяется при любом методе | принят | Значение по умолчанию задачи: проверка закрывает и чтение через DNS rebinding |
| Часть с подъёмом версии | отклонён | Форк сохраняет строку версии апстрима и не публикует релизы, так решил `PvtKaefsky` |
| Workflow CI | отклонён | Задача его не требует |

## Итоги

| Результат | Подтверждение | Источник |
| --- | --- | --- |
| Из файлов, существовавших в `main`, изменён только `companion/web.go` | `git diff --diff-filter=DMRT --name-only origin/main...6342705` выводит одну строку `companion/web.go` | Запуск 2026-12-20 на `6342705` |
| Все тесты компаньона проходят, включая пять тестов защиты | `go test -count=1 -v ./...` в `companion/`: 157 тестов `PASS`, среди них `Test_GUARD_1_…`…`Test_GUARD_5_…` | Запуск 2026-12-20 на `6342705`, Go 1.24.7, Linux x86_64 |
| Полная сборка со сквозным тестом проходит и не оставляет изменений в дереве | `bash build.sh` завершился с кодом 0 за 95 с и вывел `Built build/ViceNet-2.1.63-vise.zip`, после него `git status --porcelain` пуст | Запуск 2026-12-20 на `6342705` в отдельном рабочем дереве, Linux x86_64, clang и LLD 18.1.3 |
| Проверки пробы, запущенные на хосте без Docker: `quickstart` и `dashboard-guard` проходят на голове и падают на базе, `spec-trace` проходит на обеих | Таблица в разделе «Проверка» записи [ADR-VIC-7](nested/ADR-VIC-7-fork-docs-probe.md) | Запуск на `b64ac1f` |

## Риски и непроверенное

- Поведение в игре не проверено: игру запускает только `PvtKaefsky`.
- То, что ключ уходит на чужой адрес, установлено чтением `companion/llm.go` и не воспроизводилось.
- DNS rebinding через непроверенный `Host` не проверялся.
- Если панель слушает порт 80, браузер отправляет `Host: localhost` без порта ([RFC 9110, раздел 7.2](https://www.rfc-editor.org/rfc/rfc9110#section-7.2)), а сценарий GUARD-1 в `docs/requirements.md` разрешает только `localhost:<port>`, поэтому такой запрос получит HTTP 403. Требование оставлено в том виде, в каком его задаёт постановка задачи.
- A/B-проба в Docker на момент записи не запускалась.

## Развёртывание

1. `PvtKaefsky` запускает `bash build.sh`, закрывает игру и ставит новый `ViceNet.exe` через `install.bat` из собранного архива.
2. `PvtKaefsky` открывает на панели **LLM Roles & Providers** и проверяет `base_url` каждого провайдера. Адрес, изменённый до исправления, остаётся в `config.json`, пока его не исправят.
3. `PvtKaefsky` заводит в `trevaun23/ViceNET` задачу о записи с чужих origin с воспроизведением и причиной из [#3](https://github.com/PvtKaefsky/ViceNET/issues/3).

## Дочерние решения

| Решение | Pull request | О чём |
| --- | --- | --- |
| [ADR-VIC-4](nested/ADR-VIC-4-dashboard-guard-spec.md) | [#4](https://github.com/PvtKaefsky/ViceNET/pull/4) | Требования к защите панели по `Host` и `Origin` в `docs/requirements.md` |
| [ADR-VIC-5](nested/ADR-VIC-5-fork-labels.md) | [#5](https://github.com/PvtKaefsky/ViceNET/pull/5) | Метки форка в `.github/labels.json` |
| [ADR-VIC-6](nested/ADR-VIC-6-dashboard-origin-guard.md) | [#6](https://github.com/PvtKaefsky/ViceNET/pull/6) | Защита `forkWebGuard` и её подключение в `runWeb` |
| [ADR-VIC-7](nested/ADR-VIC-7-fork-docs-probe.md) | [#7](https://github.com/PvtKaefsky/ViceNET/pull/7) | `CLAUDE.md`, документация форка и A/B-проба |
