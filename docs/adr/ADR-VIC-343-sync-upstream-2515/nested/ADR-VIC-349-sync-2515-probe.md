# ADR-VIC-349: проверки пробы для upstream 2.5.15

- Статус: На рассмотрении
- Дата: 2027-01-02
- Pull request: [#349](https://github.com/PvtKaefsky/ViceNET/pull/349)
- Задачи: #340
- Ответственный: `PvtKaefsky`
- Родительское решение: [ADR-VIC-343](../ADR-VIC-343-sync-upstream-2515.md)

## Контекст

- Синхронизация с upstream 2.5.15 добавляет разбор русских реплик игры и ответов на приглашение ([#341](https://github.com/PvtKaefsky/ViceNET/issues/341), сценарии с `RUORD-123` по `RUORD-126`) и русские тексты панели и игры ([#342](https://github.com/PvtKaefsky/ViceNET/issues/342), сценарии с `DASH-107` по `DASH-113`).
- В пробе (`probe/checks.sh`) не было отдельных проверок для этих изменений.
- Образ пробы (`probe/Dockerfile`) содержит Go, `clang` и Python 3, но не содержит Node, поэтому проба не выполняет `tests/fork_dashboard_i18n.js`.

## Ограничения

- Часть меняет только `probe/checks.sh` и этот ADR.

## Решение

- `line-meaning` запускает тесты с `RUORD-123` по `RUORD-126` через функцию `scenarios`. Проверка проходит, только если у каждого названного сценария есть пройденный тест.
- `dashboard-texts` запускает ViceNet с языком `ru` без провайдера ИИ, передаёт 26 новых текстов в `POST /api/i18n/translate` и проходит, только если каждый ответ содержит кириллицу.

## Последствия

- Поломку разбора русских реплик и пропажу проверяемых русских текстов из словаря проба показывает отдельными проверками.

## Альтернативы

| Вариант | Итог | Основание |
| --- | --- | --- |
| Запрос к `POST /api/i18n/translate` | принят | работает в нынешнем образе пробы |
| Запуск `tests/fork_dashboard_i18n.js` | отклонён | в образе нет Node и браузера, а `probe/Dockerfile` не входит в эту часть |
| Выборка из 26 текстов | принят | в выборке есть тексты настроек, карточек ролей, списка заданий, вкладки `Identity`, страницы логов и Live Feed |

## Проверка

Метрика: итог проверки в `checks.jsonl`. Условия: Linux без Docker, копия `probe/checks.sh` из этого pull request, в которой оставлены только `spec-trace` и две новые проверки.

| Дерево | `line-meaning` | `dashboard-texts` | `spec-trace` |
| --- | --- | --- | --- |
| `6e9cf56`, `main` | fail | fail | pass |
| `3d2b4f5`, ветка синхронизации | pass | pass | pass |
| `3d2b4f5` без `companion/fork_native_speech.go` и с прежним `companion/fork_activities.go` | fail | pass | pass |
| `3d2b4f5` с прежним `companion/fork_i18n_ru.json` | pass | fail | pass |

Все 65 проверок `probe/checks.sh`, включая `quickstart`, прошли на `3d2b4f5` в Linux без Docker с библиотекой Luau `3d91c9d5`. В этом прогоне `dashboard-texts` проверяла 27 текстов. Затем из списка убран один текст, добавленный в 2.5.8, и `dashboard-texts` повторена на `6e9cf56`, на `3d2b4f5` и на дереве с прежним словарём с тем же итогом. Ячейка дерева без `companion/fork_native_speech.go` измерена со списком из 27 текстов.

## Риски и непроверенное

- `dashboard-texts` проверяет словарь, а не вид страницы. Шаблоны `page:` и отрисовку проверяют только сценарии с `DASH-107` по `DASH-113` в `tests/fork_dashboard_i18n.js`, который проба не выполняет.
- `spec-trace` засчитывает эти сценарии по строкам того же файла.
- Проба в Docker не запускалась.
