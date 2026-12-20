# ADR-VIC-7: соглашения форка, его документация и A/B-проба

- Статус: На рассмотрении
- Дата: 2026-12-20
- Pull request: [#7](https://github.com/PvtKaefsky/ViceNET/pull/7)
- Задачи: #2, #3
- Ответственный: `PvtKaefsky`
- Родительское решение: [ADR-VIC-1](../ADR-VIC-1-fork-setup-origin-guard.md)

## Контекст

- `PvtKaefsky/ViceNET` это форк `trevaun23/ViceNET`. До этого изменения в форке не было `CLAUDE.md`, `docs/README.md`, `docs/architecture.md`, `docs/glossary.md` и `probe/` (задача #2).
- Корневой `README.md` принадлежит апстриму и менялся в 51 из 62 коммитов апстрима без слияний (задача #2). Шаблонная проверка `quickstart` в `probe/checks.sh` из навыка `repository-setup` читает блок `sh quickstart` из `README.md`.
- Шаблонная проверка `spec-trace` читает только `docs/specs/*.md`. Спецификация форка лежит в `docs/requirements.md`, её сценарии GUARD-1…GUARD-5 обоснованы в [ADR-VIC-4](ADR-VIC-4-dashboard-guard-spec.md).
- `plugin/build.sh` вызывает `clang++`, `lld-link` и `llvm-dlltool` по этим именам. Пакеты Debian кладут их в `/usr/lib/llvm-<версия>/bin`.
- `companion/go.mod` требует `go 1.24.7`. Компаньон по умолчанию слушает порт 8080 (`companion/config.go`).

## Ограничения

- Форк не меняет файлы апстрима, кроме перечисленных в `docs/fork.md`, поэтому вся работа этой части лежит в новых файлах.
- Проба запускает проверки без сети, а `/work` смонтирован только для чтения. `companion/go.mod` не перечисляет зависимостей, поэтому `go build` и `go test` обходятся без сети.

## Решение

- `CLAUDE.md` в корне задаёт правила форка: какие пути принадлежат апстриму, где лежит код форка, как ведутся комментарии, какие файлы генерирует `bash build.sh`, как форк синхронизируется с апстримом и какими командами проверяется.
- Главная страница форка лежит в `docs/fork.md`. В ней есть Quick Start с блоком `sh quickstart`, который запускает `bash build.sh`, порядок синхронизации и таблица файлов апстрима, которые меняет форк, со ссылками на решения.
- `docs/README.md` индексирует `docs/`: четыре файла апстрима, новые документы и `docs/adr/`.
- `docs/architecture.md` и `docs/glossary.md` построены по шаблонам навыка `repository-setup` и содержат только факты из кода. Архитектурного теста нет, потому что его шаблон написан для репозиториев на Python.
- `probe/Dockerfile` строит образ от `golang:1.24-bookworm`, ставит `clang`, `lld`, `llvm`, `python3`, `git` и `curl` и создаёт в `/usr/local/bin` ссылки `clang++`, `lld-link` и `llvm-dlltool` на старшую установленную версию LLVM. `GOTOOLCHAIN=local` запрещает Go скачивать другой инструментарий.
- `probe/checks.sh` начинается с шаблона. Проверка `quickstart` читает `docs/fork.md`, а `spec-trace` читает `docs/requirements.md`.
- Проверка `dashboard-guard` собирает Linux-компаньон в клоне `/work`, запускает его с пустой папкой данных на порту 8080 и отправляет POST из сценария GUARD-2. Она проходит, если ответ равен 403, `GET /api/providers` по-прежнему возвращает `https://openrouter.ai/api/v1` для `openrouter`, а тот же POST без `Origin` возвращает 200. Компаньон останавливается до записи результата.

## Последствия

- Сессия, которая работает в форке, читает правила из `CLAUDE.md` и не трогает `README.md`, `CHANGELOG.md` и строки версии апстрима.
- A/B-проба сравнивает три проверки: `quickstart`, `spec-trace` и `dashboard-guard`.

## Альтернативы

| Вариант | Итог | Основание |
| --- | --- | --- |
| Главная страница форка в `docs/fork.md`, корневой `README.md` остаётся от апстрима | принят | Значение по умолчанию в задаче: `README.md` менялся в 51 из 62 коммитов апстрима |
| Quick Start в корневом `README.md` | отклонён | Каждая синхронизация с апстримом давала бы конфликт |
| `quickstart` читает блок `sh quickstart` из `docs/fork.md` | принят | Значение по умолчанию в задаче |
| `spec-trace` читает `docs/requirements.md` | принят | Спецификация форка лежит в этом файле, а `docs/specs/` нет |
| Ссылки без суффикса версии на старшую версию LLVM в образе | принят | `plugin/build.sh` вызывает инструменты без суффикса |
| Порт проверки `dashboard-guard` задаётся в `config.json` | отклонён | Задача требует пустую папку данных, а в контейнере без сети порт 8080 свободен |

## Проверка

Команда: `CHECKS_WORK=<дерево> CHECKS_OUT=<файл> bash probe/checks.sh`, запущенная 2026-12-20 на хосте Linux x86_64 с 4 ядрами, Go 1.24.7, clang и LLD 18.1.3 из Ubuntu и Python 3.13.18, с доступом в сеть. Деревья:

- голова: файлы коммита `b64ac1f`;
- база: `11a399b` с `probe/` из `b64ac1f`;
- удаление: файлы `b64ac1f`, где в `runWeb` вызов `forkWebGuard(dashboardManual(mux))` заменён на `dashboardManual(mux)`, а из `docs/fork.md` убран блок `sh quickstart`.

| Дерево | `quickstart` | `spec-trace` | `dashboard-guard` |
| --- | --- | --- | --- |
| голова | pass, 103 с | pass | pass: 403, `https://openrouter.ai/api/v1`, 200 |
| база | fail: в дереве нет `docs/fork.md` | pass: нет `docs/requirements.md` | fail: 200, `https://attacker.example/v1`, 200 |
| удаление | fail | pass | fail: 200, `https://attacker.example/v1`, 200 |

## Риски и непроверенное

- Сборка образа и запуск в Docker не проверены: в облачной среде нет демона Docker.
- Не проверено, собирает ли `clang++` из Debian bookworm плагин так же, как версия LLVM на хосте.
- Тег `golang:1.24-bookworm` плавающий. Он удовлетворяет `go 1.24.7`, пока выходят версии 1.24.
- Если порт 8080 занят, проверка `dashboard-guard` падает. В изолированном сетевом пространстве контейнера других слушателей нет.
