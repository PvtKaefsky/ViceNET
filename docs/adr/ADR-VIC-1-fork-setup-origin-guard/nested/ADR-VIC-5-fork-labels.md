# ADR-VIC-5: Метки форка в .github/labels.json

- Статус: На рассмотрении
- Дата: 2026-12-20
- Pull request: [#5](https://github.com/PvtKaefsky/ViceNET/pull/5)
- Задачи: #2
- Ответственный: PvtKaefsky
- Родительское решение: [ADR-VIC-1](../ADR-VIC-1-fork-setup-origin-guard.md)

## Контекст

В `PvtKaefsky/ViceNET` нет файла `.github/labels.json` (`git ls-tree origin/release/fork-setup-origin-guard`). Без него `scripts/labels.sh` из харнесса не создаёт метки и не ставит их на pull request и задачи форка. Шаблон файла лежит в навыке `my-harness:repository-setup`, в `templates/github/labels.json`. По правилу навыка пути семейства `area` совпадают с каталогами верхнего уровня репозитория.

На верхнем уровне базовой ветки есть каталоги `companion/`, `docs/`, `gamedata/`, `package/`, `plugin/`, `sdk/`, `src/`, `tests/` и `tools/`. Каталоги `probe/` и `.github/` добавляют другие части того же изменения. Каталогов `research/` и `scripts/` в форке нет.

## Решение

- `.github/labels.json` копирует шаблон, и отличается от него только семейство `area`.
- Семейство `area` содержит 11 путей. Десяти каталогам верхнего уровня, девяти существующим и `probe/`, оно сопоставляет метку `area/<каталог>`, а `.github/` сопоставляет метку `area/ci` из шаблона.
- Пути `research/` и `scripts/` из шаблона в файл не входят.
- Семейства `type`, `size`, `budget`, `research` и `signal` остаются как в шаблоне.

## Последствия

- `labels.sh sync` создаёт в форке метки из файла, а `labels.sh apply --areas` ставит метку `area/` по каталогам, которые меняет pull request.
- Новый каталог верхнего уровня получает метку `area/`, только когда его путь добавлен в этот файл.

## Альтернативы

| Вариант | Итог | Основание |
| --- | --- | --- |
| Убрать семейство `research` и метку `review/escalation`, так как в форке нет `research/` | отклонён | Задача меняет в шаблоне только пути `area`. Метки `spec`, `research`, `hyp/<n>` и `review/escalation` задаёт раздел «Labels» навыка `my-harness:task-delegation` |
| Оставить пути `research/` и `scripts/` из шаблона | отклонён | Таких каталогов в форке нет |

## Риски и непроверенное

- `labels.sh sync` на этом файле не запускался: метки синхронизирует сводная ветка после слияния.
