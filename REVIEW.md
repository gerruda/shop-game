# Журнал независимого ревью — shop-game

Роль: **Judge** (независимый code reviewer, код приложения не пишет).
Проект: «От ларька до торговой сети» (тестовое задание №5, CashFactories).
Стек: Go 1.24 + SQLite (`modernc.org/sqlite`, без CGO) + vanilla JS.

Проверяется: корректность бизнес-логики и инвариантов из `PLAN.md`, соответствие схемы БД
модели/плану, пороги покрытия (unit ≥ 70 %, integration ≥ 40 %, e2e ≥ 40 %),
статический анализ (`gofmt`, `go build`, `go vet`, `golangci-lint`), читаемость,
обработка ошибок, отсутствие заглушек вместо логики.

## Как привязан вердикт

- Итерация 1 проверена по коммиту `a552f32` (`chore: scaffold Go server, CI, lint config,
  coverage gates, domain model`), а не по текущему рабочему дереву: во время ревью developer
  уже вносил изменения следующих итераций (HEAD успел стать `5cf936b`, затем появились
  незакоммиченные правки `internal/api`, `internal/engine`, `cmd/server/main.go`,
  `internal/domain/models.go`, `migrations/001_init.sql`). Все ссылки «файл:строка» даны
  для состояния **`a552f32`**.
- Окружение проверки: `go1.24.4 linux/amd64`, кеши через `source scripts/dev-env.sh`,
  locale ru_RU (влияет только на косметику вывода, см. N9).

## Сводная таблица итераций

| Итерация | Что сделано | Вердикт | Замечания | Исправлено |
|---|---|---|---|---|
| 1 | Каркас: `go.mod`, `Makefile`, `.golangci.yml`, `.github/workflows/ci.yml`, `scripts/check_coverage.sh`, `scripts/dev-env.sh`, `migrations/001_init.sql`, `internal/domain` (модели + unit-тесты валидации), `cmd/server` (healthz) | **request-changes** | Блокирующие B1–B7, неблокирующие N1–N13 (разделы ниже) | Не на момент проверки; частично закрыто следующим коммитом `5cf936b` (tidy в `go.mod`, появился `internal/store`) — требует перепроверки |
| 2 | SQLite-репозиторий, миграции, сид, integration-тесты | ожидает задачи от Lead | — | — |
| 3 | Engine: поставка/продажа/вывод/расход, сверка, этапы, адаптация, симуляция дня | ожидает задачи от Lead | — | — |
| 4 | API: роутинг, хендлеры, валидация, JSON-ошибки | ожидает задачи от Lead | — | — |
| 5 | E2E: сервер на случайном порту, сквозные сценарии | ожидает задачи от Lead | — | — |
| 6 | Фронт: 6 экранов, состояния, адаптивность | ожидает задачи от Lead | — | — |
| 7 | Полировка: README, скриншоты, `make ci` зелёный, финальное ревью | ожидает задачи от Lead | — | — |

---

# Итерация 1 (`a552f32`) — вердикт: request-changes

Что понравилось: `gofmt`/`build`/`vet` чистые; unit-тесты `internal/domain` дают
**95.2 %** (порог 70 %); модели и валидации в целом аккуратные, тесты табличные;
схема БД покрывает почти все сущности из `PLAN.md §2`; коммит оформлен по плану.

Однако **зафиксированный чекпойнт «красный»**: `make ci` не проходит, CI на GitHub
на этом коммите падает в двух job'ах, а часть гейтов (пороги покрытия) не может быть
достигнута до итераций 4–5. Поэтому вердикт — `request-changes`.

## Блокирующие замечания

### B1. Makefile-цели тестов падают: каталоги будущих слоёв ещё не существуют
`Makefile:25,29,33` — `./internal/engine/...`, `./internal/store/...`, `./internal/api/...`,
`./test/e2e/...` отсутствуют в этом коммите. Проверено на `a552f32`:

```
make test-unit        → FAIL ./internal/engine/... [setup failed], exit 2
make test-integration → FAIL ./internal/store/... + ./internal/api/... [setup failed], exit 2
make test-e2e         → FAIL ./test/e2e/... [setup failed], exit 2
make cover            → exit 2 (падает на test-unit, до check_coverage.sh не доходит)
```

Следствие: `make ci` красный с итерации 1 минимум до итерации 5 (e2e появляется по плану
только в итерации 5), а пороги покрытия из `PLAN.md §12` не проверяются вообще.
Требуется: либо цели тестов должны пропускать ещё не созданные пакеты (например,
через `go list` с фильтрацией и `|| true`), либо ввести пакеты-заглушки
(`doc.go` с `package engine` и т.п.), а e2e-таргет включать по мере появления каталога.
После правки `make test`/`make cover`/`make ci` обязаны быть зелёными на каждом чекпойнте.

### B2. `scripts/check_coverage.sh` не исполняемый — `make cover` не сможет его запустить
`Makefile:37-39` вызывает `@./scripts/check_coverage.sh ...`, но в git файл хранится с режимом
`100644` (`git ls-tree a552f32 scripts/`), в рабочем дереве — `-rw-------`.
Проверено: `./scripts/check_coverage.sh` → `Отказано в доступе` (exit 126).
Даже когда все тесты станут зелёными, `make cover` упадёт на запуске скрипта.
Требуется: `chmod +x scripts/check_coverage.sh` и закоммитить режим `100755`
(`git update-index --chmod=+x`). Сам скрипт по логике корректен — см. N9/проверки.

### B3. `make fmt-check` маскирует ошибку gofmt; CI при этом падает
`Makefile:48`: `@out=$$(gofmt -l $(FMT_DIRS)); if [ -n "$$out" ]; ...` — при ошибке gofmt
(например, отсутствующем каталоге) `out` пустой, скрипт завершается с exit 0.
Проверено на `a552f32`: `gofmt -l cmd internal test` → exit 2 (`stat test: no such file or
directory`), но `make fmt-check` → **exit 0**. При этом CI-шаг `.github/workflows/ci.yml:21-24`
исполняется под `bash -e` и падает с exit 2 на том же коммите (проверено эмуляцией
`bash -e -o pipefail -c ...` → exit 2). То есть локально «зелено», в CI — красно.
Причина: каталог `test/` не отслеживается git (пустой каталог в git не попадает).
Требуется: (1) пробрасывать код возврата gofmt — `out=$$(gofmt -l $(FMT_DIRS)) || exit $$?`;
(2) не включать `test` в `FMT_DIRS` до появления e2e-каталога, либо создать
отслеживаемый файл в `test/` уже сейчас; (3) CI должен вызывать `make fmt-check`,
а не дублировать команду (см. N8).

### B4. CI job `quality` падает на `go mod tidy` + `git diff --exit-code`
`go.mod:5-15`: все 10 зависимостей помечены `// indirect`, но ни один Go-файл их не импортирует
(SQLite-слой появится только в итерации 2). Проверено на `a552f32`: `go mod tidy` удаляет
весь блок `require` из `go.mod` и все 21 строку `go.sum` → `.github/workflows/ci.yml:29-32`
(`go mod tidy; git diff --exit-code go.mod go.sum`) завершается с exit 1.
Требуется: не коммитить неиспользуемые зависимости (или добавить их вместе с реальным
импортом в итерации 2). Отмечено: в следующем коммите `5cf936b` `modernc.org/sqlite`
стал прямой зависимостью и `go.sum` заполнен — проверить, что tidy-check там стабилен.
До итерации 2 tidy-check в CI следует хотя бы не блокировать (или он должен проходить).

### B5. `make run` не работает: Makefile передаёт незарегистрированный флаг
`Makefile:18` — `$(GO) run ./cmd/server --db $(DB)`, но `cmd/server/main.go:12` определяет только
`-addr`. Проверено: `go run ./cmd/server --db /tmp/x.db` → `flag provided but not defined: -db`,
exit 2. Расхождение с `PLAN.md:128` (обещаны флаги `--port`, `--db`, `--reset`).
Требуется: либо зарегистрировать `-db` (и план-флаги) сразу, либо убрать `--db` из `run`
до появления хранилища. Сейчас цель `run` нерабочая.

### B6. В схеме отсутствует `demand_model.window`, он же отсутствует в модели
`migrations/001_init.sql:66-71` — у `demand_model` есть только `product_id`, `base_demand`,
`weight`, `updated_day`; `PLAN.md:42` требует ещё `window` («число дней наблюдения»),
и `internal/domain/models.go:186-191` (`DemandModel`) поля `Window` тоже не имеет.
Без окна наблюдения реализация `PLAN.md §5` (экспоненциальное сглаживание по накопленным
данным) не сможет отчитываться, за какой период считались данные. При этом `demand_history`
(`001_init.sql:73-80`) соответствует плану. Требуется: добавить `window INTEGER NOT NULL
DEFAULT ... CHECK (window > 0)` в схему и `Window int` в `DemandModel` (или исправить PLAN).

### B7. `created_at TEXT` в схеме vs `time.Time` в модели — прямое сканирование не работает
`migrations/001_init.sql:9` (`game.created_at TEXT ... DEFAULT (datetime('now'))`) и `:47`
(`operation.created_at TEXT ...`), а в модели `internal/domain/models.go:127` и `:170` —
`CreatedAt time.Time`. Проверено на реальном `modernc.org/sqlite v1.34.5`:

```
scan TEXT->time.Time: err=sql: Scan error ... unsupported Scan, storing driver.Value
type string into type *time.Time
raw value type: string value=2026-12-08 06:33:43
DATETIME decltype -> time.Time: err=<nil>
```

То есть store-слою придётся вручную парсить строку (и это надо явно решить и покрыть тестом
до API-слоя), либо объявить колонки как `DATETIME` (драйвер сам возвращает `time.Time`).
Требуется зафиксировать контракт: `DATETIME` в схеме или явный парсинг `TEXT` в store.

## Неблокирующие замечания (стоит исправить в ближайших итерациях)

### N1. `PRAGMA foreign_keys` действует только на соединение, применившее миграцию
`migrations/001_init.sql:1` — `PRAGMA foreign_keys = ON;` выполняется один раз. Проверено:
на отдельном `*sql.DB` к той же БД `foreign_keys = 0`, и вставка `inventory.shop_id = 999`
(несуществующий магазин) проходит. `journal_mode` — свойство файла, WAL сохраняется (проверено:
`wal` на обоих соединениях), но FK — нет.
Рекомендация: включать FK через DSN каждого соединения (`modernc.org/sqlite` поддерживает
`?_pragma=foreign_keys(1)`), а `journal_mode=WAL` тоже задавать в DSN; прагмы в SQL-файле
оставить как «на всякий случай» нельзя — они не гарантируют ничего для пула соединений.
Дополнительно: если миграции будут применяться внутри транзакции, `PRAGMA journal_mode`
вернёт ошибку, а `PRAGMA foreign_keys` молча станет no-op.

### N2. Нет CHECK-ограничений на enum-поля и знаки ledger-операций
Проверено на живой SQLite: принимаются `game.stage='bogus'` (`001_init.sql:4-10`),
`shop.kind='kiosk'` (`:12-18`), `product.available_from_stage='bogus'` (`:20-28`),
`operation.type='bogus'` (`:37-49`), `operation.qty=-5` для sale и `expense +500`
(несовпадение знака). Валидация в `internal/domain` это ловит, но БД — последний рубеж,
и `PLAN.md §2.5-2.7` перечисляет допустимые значения как доменные enum. Рекомендация:
добавить `CHECK (stage IN ('stall','store','network'))`, `CHECK (kind IN ('stall','store'))`,
`CHECK (type IN (...))`, `CHECK (qty >= 0)`, и ограничение знака `amount` по типу.

### N3. `ErrValidation` — мёртвый sentinel, а его тест тавтологичен
`internal/domain/models.go:214` объявляет `ErrValidation`, но ни один `Validate()` его не
оборачивает (`ValidationError` не имеет `Unwrap`), поэтому `errors.Is(err, ErrValidation)`
из API-слоя не сработает. Тест `internal/domain/models_test.go:201-204` проверяет
`errors.Is(ErrValidation, ErrValidation)` — это всегда true и ничего не тестирует
(искусственное покрытие). Рекомендация: либо оборачивать ошибки
(`fmt.Errorf("%w: %s", ErrValidation, ...)` или `Unwrap` в `ValidationError`), либо удалить
sentinel и тест, оставив `errors.As` по `*ValidationError` (API-слой сможет маппить в 400).

### N4. Пробелы в `Operation.Validate`
`internal/domain/models.go:274-291`: для `OpSale` проверяется только `Amount < 0`
(`:284`), т.е. `qty=1, amount=0` считается валидной продажей; для `OpTransfer`
(`:72`) знак/обязательность `amount` не проверяются вообще; для countable-операций
допускается `qty=0` (`:278`). Рекомендация: `qty > 0` для `IsCountable()`,
`amount > 0` для sale (и `amount < 0` для supply/expense/withdrawal/auto_order —
это уже есть), явно описать контракт `transfer`; сверку `amount == qty*unit_price`
оставить engine, но проверять там обязательно.

### N5. Не у всех сущностей есть `Validate`, тип `Shop.Kind` не типизирован
`Game` (`models.go:122-128`) и `Inventory` (`:151-155`) не имеют `Validate()` (день/деньги
игрока/`qty >= 0` — инварианты этапов и остатков); `Shop.Validate` (`:242-254`) не проверяет
`OpenedDay >= 1`; `Shop.Kind` — `string` (`:133`) при том, что `Stage` — типизированный enum
(`:13-19`), а `KindStall/KindStore` (`:96-99`) — просто константы. Для консистентности
стоит ввести `ShopKind` с `Valid()` и использовать его в модели/валидации.

### N6. `OpTransfer` не описан в PLAN §2.5
`internal/domain/models.go:72` добавляет тип `transfer`, но `PLAN.md:31` перечисляет типы
`supply|sale|expense|withdrawal|auto_order`. В `PLAN.md §4` переводы между магазинами
упомянуты (этап «сеть»), поэтому тип нужен, но план должен быть синхронизирован
(или тип вводится в итерации, где реализуются магазины сети).

### N7. `make ci` не запускает `lint`, тесты гоняются дважды
`Makefile:59` — `ci: fmt-check build vet test cover`, а `PLAN.md:191` требует
`fmt-check + build + vet + lint + все тесты + cover`. Линтер в локальной цели отсутствует.
Плюс `cover` (`:36-39`) зависит от `test-unit test-integration test-e2e`, а `ci` уже включает
`test` — набор тестов выполняется минимум дважды. Рекомендация: добавить `lint` в `ci`
и не дублировать прогоны (например, `cover` не должен быть зависимостью `ci` вместе с `test`).

### N8. CI дублирует Makefile-логику вместо вызова целей
`.github/workflows/ci.yml:21-28` инлайнит `gofmt`/`go build`/`go vet`, а `PLAN.md:186` требует
`make fmt-check build vet tidy`. Дубль уже привёл к расхождению: локальный `make fmt-check`
проходит при ошибке gofmt (B3), а CI-шаг падает. Плюс `ci.yml:56-63` прогоняет
`make test-*`, после чего `make cover` снова запускает те же три набора. Рекомендация:
в job'ах вызывать цели Makefile, чтобы правила были в одном месте.

### N9. `check_coverage.sh`: логика верна, но вывод зависит от locale
Скрипт проверен standalone: порог 70 при покрытии 95.2 % → pass; порог ровно 95.2 → pass
(граница `>=`); порог 95.3 → fail (exit 1); отсутствующий профиль → exit 1; без аргументов →
exit 1. Число парсится из строки `total:` корректно. Замечание: при ru_RU awk печатает
дробную часть с запятой (`95,2%`) — косметика, но для воспроизводимости стоит
`LC_ALL=C` (в CI будет точка). Формулировку `PLAN.md:173` («fail при ≤») стоит привести
к `PLAN.md:174` («>=»), чтобы не было двусмысленности — код реализует `>=`.

### N10. В миграциях нет учёта версии схемы
`migrations/001_init.sql` идемпотентен (`CREATE TABLE IF NOT EXISTS`), `PLAN.md §8` говорит
«применяется при старте», но таблицы `schema_migrations`/`PRAGMA user_version` нет. Для 001
этого достаточно, но при появлении 002+ без bookkeeping невозможно понять, применена ли
миграция. Достаточно либо `PRAGMA user_version`, либо явное правило «сброс = удалить БД»
и не плодить миграции (зафиксировать в README итерации 7).

### N11. `golangci-lint` локально не установлен — `make lint` не проверен
В окружении `golangci-lint` отсутствует (`command not found`, exit 127), поэтому `make lint`
и `.golangci.yml` проверить исполнением не смог. CI использует
`golangci/golangci-lint-action@v7` с `version: v2.1`; конфиг `.golangci.yml` оформлен
под v2 (`version: "2"`, `linters.default: standard`, включены `misspell`, `gosec`,
`formatters: gofmt`) и соответствует составу из `PLAN.md:156-157`. Учесть: до появления
README установка линтера нигде не описана (кроме `PLAN.md:156`).

### N12. `scripts/dev-env.sh` — только для песочницы
`scripts/dev-env.sh:9-10`: `GOFLAGS` получает ведущий пробел при пустом значении (безвредно),
`GOSUMDB=off` отключает проверку контрольных сумм — допустимо в этой среде, но не должно
попадать в CI (не попадает). `set -u` (строка 5) «протекает» в интерактивный shell при
`source`; можно ограничить `set +u` после вычислений или вынести в подшелл.
Сам скрипт работает: `GOCACHE`/`GOMODCACHE` внутри репозитория, сборка/тесты идут.

### N13. `.gitignore` и прочее — ок
`*.out`, `coverage/`, `/bin/`, `/.gocache/`, `/.gomodcache/`, `/data/`, `*.db*` закрыты;
артефакты не попадут в git. Замечаний нет.

## Выполненные проверки (итерация 1, коммит `a552f32`)

| Проверка | Команда | Результат |
|---|---|---|
| Версия Go | `go version` (после `source scripts/dev-env.sh`) | `go1.24.4 linux/amd64`, ок |
| Форматирование | `gofmt -l cmd internal test` | **exit 2**: `stat test: no such file or directory` (B3) |
| Форматирование через Make | `make fmt-check` | exit 0 — ошибка замаскирована (B3) |
| CI-эквивалент gofmt | `bash -e -o pipefail -c 'out=$(gofmt -l cmd internal test); ...'` | **exit 2** — CI красный (B3) |
| Сборка | `go build ./...` | OK |
| Веттинг | `go vet ./...` | OK |
| Unit-тесты домена | `go test -count=1 -cover ./internal/domain/...` | `ok`, **coverage 95.2 %** |
| Unit-таргет | `make test-unit` | exit 2: `internal/engine` не существует (B1) |
| Integration-таргет | `make test-integration` | exit 2: `internal/store`/`internal/api` не существуют (B1) |
| E2E-таргет | `make test-e2e` | exit 2: `test/e2e` не существует (B1) |
| Пороги покрытия | `make cover` | exit 2 — до `check_coverage.sh` не доходит (B1) |
| `go mod tidy` | `go mod tidy` в чистой копии `a552f32` | удаляет весь `require` и 21 строку `go.sum` → CI tidy-check красный (B4) |
| Запуск сервера | `go run ./cmd/server --db /tmp/x.db` | exit 2: `flag provided but not defined: -db` (B5) |
| Права скрипта | `./scripts/check_coverage.sh` | `Отказано в доступе`, режим `100644` в git (B2) |
| Логика порогов | `check_coverage.sh` c профилями: 70; 95.2; 95.3; missing; no-args | pass; pass (граница); fail; fail; fail — логика корректна (N9) |
| Схема БД | прогон `migrations/001_init.sql` через `modernc.org/sqlite v1.34.5` на temp-БД | миграция выполняется (multi-statement OK); WAL = `wal`; FK per-connection (N1); нет `window` (B6); `created_at TEXT` не сканируется в `time.Time` (B7); enum-поля без CHECK (N2) |
| Линтер | `golangci-lint run ./...` | не установлен локально, не проверено (N11) |

## Что ожидаю увидеть/перепроверить в следующих итерациях

1. `make test`, `make cover`, `make ci` зелёные на каждом чекпойнте; пороги покрытия реально
   применяются (unit ≥ 70, integration ≥ 40, e2e ≥ 40).
2. Инварианты поставки/продажи/вывода и сверка `shop.money == start + Σsales − Σsupplies −
   Σexpenses − Σwithdrawals` реализованы в engine и покрыты unit-тестами (не заглушки).
3. Разделение денег магазина и личных денег игрока; отчёт показывает сверку.
4. Адаптация: `weight` меняется только для будущих симуляций, `demand_history` хранит
   `weight_before/weight_after`, есть сброс; `window` из B6 учтён.
5. Миграция применяется на каждом соединении с включёнными FK (N1) и решённым контрактом
   `created_at` (B7).
6. Этапы: ларёк → магазин (`money ≥ 10 000`) → сеть (`money ≥ 50 000` и `day ≥ 30`),
   переходы не ломают сверку.
