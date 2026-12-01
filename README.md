# ВышBuild — проверка сдач ДЗ «на сборку»

> «Если зелёное — можно спать»

Микросервисная серверная часть: студент загружает работу, система сохраняет файл,
синхронно прогоняет эвристическую проверку «похоже ли это на собираемый проект»
и сохраняет build report. Преподаватель смотрит сводку по заданию.

## Запуск

```bash
docker compose up --build
```

| Что | Адрес |
|---|---|
| Gateway (API + HTML-форма сдачи) | http://localhost:8080 |
| Дашборд по заданию | http://localhost:8080/assignments/hw-3/dashboard |
| Swagger UI | http://localhost:8090 |
| Postman | `postman/vyshbuild.postman_collection.json` |

Наполнить систему примерами (4 сдачи разного качества) и получить сводку:

```bash
scripts/demo.sh              # по умолчанию http://localhost:8080
```

Тесты (в каждом сервисе свой Go-модуль, только стандартная библиотека Go 1.27):

```bash
for s in storing analysis gateway; do (cd $s && go test ./...); done
```

## Архитектура

```
                ┌──────────────────────────── клиент (Postman / Swagger / браузер)
                │
                ▼
        ┌──────────────┐  multipart  ┌──────────────────┐
        │  API Gateway │────────────▶│ storing-service  │──▶ /data/files/<uuid>
        │    :8080     │             │      :8081       │──▶ /data/submissions.json
        │              │  JSON       ├──────────────────┤
        │ оркестрация, │────────────▶│ analysis-service │──▶ /data/reports.json
        │ сводки, HTML │             │      :8082       │
        └──────────────┘             └────────┬─────────┘
                                              │ GET /files/{id}
                                              └──────────▶ storing-service
```

У каждого сервиса своё хранилище (свой docker volume), общей БД нет.

### Как разрезаны ответственности

| Сервис | Отвечает за | Владеет данными |
|---|---|---|
| **storing** | приём и выдача файлов; учёт сдач (кто, когда, задание, номер попытки); размер и SHA-256 | файлы, `Submission`, `Artifact` |
| **analysis** | проверка «на сборку»; хранение и выдача отчётов (с историей повторных проверок) | `Report` |
| **gateway** | единая точка входа; сценарий «сохранить → проверить»; сводка по заданию (склейка сдач и отчётов); обработка отказов; HTML-визуализация | ничем, только агрегирует |

Analysis получает от gateway только ссылку на сдачу (`submission_id`, `file_id`, …)
и сам скачивает байты из storing: файл не гоняется через gateway дважды, а analysis
можно вызвать повторно (reanalyze) без повторной загрузки.

### Слои внутри сервиса (Ports & Adapters)

Все три сервиса устроены одинаково, зависимости направлены **только внутрь**:

```
cmd/<svc>/main.go          composition root: создаёт адаптеры и связывает их через интерфейсы
internal/transport/httpapi  входящий адаптер: HTTP ↔ команды app, DTO, коды ответов
internal/infra/...          исходящие адаптеры: диск, JSON-хранилище, HTTP-клиенты, zip, uuid
internal/app                use cases + порты (интерфейсы), которые им нужны
internal/domain             сущности, value objects, инварианты, бизнес-правила
```

```
transport ──▶ app ──▶ domain ◀── infra
                 ▲                 │
                 └── реализует ────┘   (infra реализует порты app)
```

* `domain` не импортирует ничего из `internal/` и никаких `net/http`, `encoding/json`,
  `os`, `archive/*`. Это проверяет **архитектурный тест**
  `internal/domain/arch_test.go` в каждом сервисе: если кто-то протащит в домен
  HTTP или JSON, `go test` упадёт.
* Порты (`SubmissionRepository`, `BlobStorage`, `ArtifactSource`, `ProjectInspector`,
  `SubmissionStore`, `Analyzer`, `IDGenerator`, `Clock` и т. д.) объявлены в `app`, то есть
  на стороне потребителя. Адаптеры в `infra` их реализуют. Хендлеры зависят
  от интерфейса `UseCases`, а не от конкретного `*Service`.
* Доменные типы без json-тегов. В JSON-хранилищах свои record-типы, в транспорте —
  свои DTO, а маппинг в домен и обратно делается на границе.

### Использованные паттерны

| Паттерн | Где | Зачем |
|---|---|---|
| Hexagonal / Ports & Adapters, Dependency Inversion | все сервисы | домен и сценарии не знают про HTTP, диск, zip |
| Composition Root | `cmd/*/main.go` | единственное место, которое знает конкретные реализации |
| Repository | `app.SubmissionRepository`, `app.ReportRepository` → `infra/jsonrepo` | хранилище меняется (JSON → SQLite/Postgres) без правок app/domain |
| Adapter / Anti-Corruption Layer | `gateway/internal/infra/clients`, `analysis/internal/infra/storeclient` | HTTP-коды и JSON внутренних сервисов переводятся в доменные типы и `ServiceError` |
| Strategy | `domain.Rule`, `domain.LanguageProfile` | новая проверка или язык — новый тип, движок не меняется |
| Domain Service | `domain.BuildChecker` | общие правила → определение языка → правила профиля |
| Factory / конструкторы с инвариантами | `NewSubmission`, `NewStudent`, `NewAssignmentID`, `NewReport`, `NewSubmissionRef` | невалидную сущность нельзя создать; статус отчёта всегда согласован с проверками |
| Value Object | `Student`, `AssignmentID` | валидация до записи файла на диск |
| Facade + Orchestrator | `gateway/internal/app.Service` | сценарий «сохранить → проверить», склейка сводки |
| DTO + Mapper | `transport/httpapi/dto.go`, `infra/*/dto.go`, record-типы | внешний контракт отделён от модели |
| Middleware (Decorator над `http.Handler`) | `logRequests`, `recoverer` | логирование и защита от паники |

## User flow

1. **Студент** отправляет форму (`POST /submissions`, multipart: `student`, `assignment_id`, `file`)
   или заполняет HTML-форму на `http://localhost:8080`.
   В ответе: сдача, номер попытки, `build_status` и отчёт со списком проверок.
2. Если сдать повторно, номер попытки увеличится (`attempt = 2, 3, …`). Все попытки хранятся.
3. **Преподаватель** запрашивает `GET /assignments/{id}/reports`. В ответе:
   * `summary` — сколько студентов с зелёным, красным и непроверенным билдом
     (считается **по последней попытке** каждого студента);
   * `students` — по каждому: число попыток, последняя попытка, был ли хоть раз зелёный билд;
   * `submissions` — все попытки с отчётами.
4. Визуализация: `GET /assignments/{id}/dashboard` (таблица по заданию) и
   `GET /reports/{id}/card` (карточка билда со списком проверок).

## Сценарий сдачи end-to-end

```
Клиент          Gateway                    storing                 analysis
  │ POST /submissions │                        │                        │
  │──────────────────▶│ 1. разбор multipart    │                        │
  │                   │ 2. POST /files ───────▶│ 3. валидация student/  │
  │                   │    (поток через Pipe)  │    assignment (domain) │
  │                   │                        │ 4. запись на диск,     │
  │                   │                        │    size + SHA-256      │
  │                   │                        │ 5. attempt = N+1,      │
  │                   │◀── 201 submission ─────│    сохранение метаданных
  │                   │ 6. POST /analyze ──────────────────────────────▶│
  │                   │                        │◀── 7. GET /files/{id} ─│
  │                   │                        │─── байты ─────────────▶│ 8. zip → Project
  │                   │                        │                        │ 9. BuildChecker
  │                   │◀──────────────────────────── 201 report ────────│10. сохранить отчёт
  │◀── 201 сдача+отчёт│                        │                        │
```

Технические детали обмена:

* Все вызовы синхронные, REST/JSON. Загрузка в storing — `multipart/form-data`.
* Таймауты HTTP-клиентов: gateway → storing 30 с (загрузка файла), gateway → analysis 15 с,
  analysis → storing 10 с. Все настраиваются через переменные окружения.
* Лимит файла 25 МБ проверяется и в gateway, и в storing (`413 file_too_large`).
* Повторная проверка: `POST /submissions/{id}/reanalyze`. Gateway берёт сдачу из storing
  и снова вызывает analysis. Создаётся новый отчёт, старые остаются в истории,
  а в сводку и в `GET /submissions/{id}` попадает последний.

## Что происходит, если Store или Analyze недоступен

Адаптер gateway переводит сетевую ошибку или таймаут в `ServiceError{Kind: Unavailable}`,
а транспорт превращает её в понятный JSON. Пустых обрывов и «500 без текста» нет.

| Ситуация | Ответ клиенту |
|---|---|
| storing недоступен при сдаче | `503 {"error":"storing_unavailable","service":"storing",…}` + `Retry-After`. Ничего не сохранено |
| analysis недоступен при сдаче | `202`: сдача **сохранена**, `build_status: "PENDING"`, `analysis_error`, ссылка `links.reanalyze` |
| analysis работает, но не может достучаться до storing | analysis отвечает `503 storing_unavailable`, gateway → `202 PENDING` с этой причиной |
| `GET /submissions/{id}` при недоступном analysis | `200`, сдача отдаётся, `build_status: "UNKNOWN"` + `analysis_error` (деградация, а не отказ) |
| сводка по заданию при недоступном storing/analysis | `503` с именем сервиса: неполная сводка вводила бы преподавателя в заблуждение |
| `GET /health` | `503` и статус по каждому сервису |
| ошибка валидации в storing | пробрасывается как есть: `400 {"error":"validation_error","field":"student",…}` |

Gateway в compose не ждёт healthcheck зависимостей (`service_started`), а у всех сервисов
стоит `restart: unless-stopped`. Поэтому отказ одного сервиса не мешает gateway отвечать.
Проверить вручную:

```bash
docker compose stop analysis   # сдача → 202 PENDING
docker compose start analysis  # POST /submissions/{id}/reanalyze → 201
docker compose stop storing    # сдача → 503 storing_unavailable
```

## Алгоритм «проверки на сборку»

Настоящую компиляцию не делаем: проверка эвристическая, по структуре проекта.
Каждая проверка — отдельная стратегия (`domain.Rule`) с важностью:
**critical** (провал делает билд красным) или **warning** (замечание, билд остаётся зелёным).
Билд `SUCCESS`, если не провалена ни одна critical-проверка. Это правило зашито
в `domain.NewReport`.

**1. Общие правила** — применяются ко всем сдачам:

| Проверка | Важность | Что проверяет |
|---|---|---|
| `non_empty` | critical | файл не 0 байт, в архиве есть файлы (минимальное требование задания) |
| `size_limit` | critical | не больше 20 МБ: большие сдачи обычно содержат сборки и зависимости |
| `archive_format` | critical | zip или одиночный исходник; `.rar/.7z/.tar.gz` → «пришлите zip»; битый zip и «.zip», который не архив, → провал |
| `safe_paths` | critical | нет путей `../` и абсолютных путей (защита от zip slip) |
| `no_junk` | warning | нет `node_modules/`, `.idea/`, `__pycache__/`, `bin/`, `obj/`, `.class`, `.exe`, `.DS_Store`, … |

Если провалена critical-проверка из общих, дальше не идём: искать язык в пустом или битом файле нет смысла.

**2. Определение языка** (`source_code`, critical): выбирается профиль с наибольшим
числом файлов исходного кода. Если исходников нет совсем (например, архив из одного README), это провал.

**3. Правила языкового профиля:**

| Язык | Файл сборки (`build_manifest`) | Входная точка (`entry_point`, critical) |
|---|---|---|
| Go | `go.mod` — critical | `package main` + `func main()` |
| Python | `requirements.txt` / `pyproject.toml` / `setup.py` / `Pipfile` — warning | `main.py`, `__main__.py`, `app.py`, `manage.py` или `if __name__ == "__main__"` |
| Java | `pom.xml` / `build.gradle(.kts)` — warning | `static void main` |
| Kotlin | `build.gradle(.kts)` / `pom.xml` — warning | `fun main` |
| C# | `*.csproj` / `*.sln` — critical | `Program.cs` или `static void Main` |
| C/C++ | `CMakeLists.txt` / `Makefile` / `meson.build` — warning | `int main(` |
| Rust | `Cargo.toml` — critical | `src/main.rs` или `src/lib.rs` |
| JS/TS | `package.json` — critical | `main` или `start` в package.json, либо `index.js/ts` и т. п. |

**Почему так.** Пустой файл, чужой формат архива, архив без кода, проект без файла
сборки или без `main` — это и есть типичные причины «не собирается» у студенческих сдач.
Для языков, где без манифеста сборка невозможна (Go-модули, .NET, Cargo, npm),
отсутствие манифеста критично. Для Python, Java и C/C++ проект можно собрать и запустить
без него, поэтому там это только предупреждение.

Распаковка защищена от zip-бомб: не больше 20 000 файлов, содержимое читается только
у файлов до 256 КБ и суммарно до 16 МБ, `io.LimitReader` не даёт обмануть себя размером из заголовка архива.

**Как добавить проверку или язык.** Проверка — это тип с методами `Name()` и `Check(domain.Project)`,
его нужно добавить в `rules.Common()`. Язык — новый элемент в `rules.Profiles()`.
Ни app, ни транспорт, ни другие сервисы менять не нужно.

## API

Полное описание — в `api/openapi.yaml` (Swagger UI: http://localhost:8090).

| Метод | Путь | Назначение |
|---|---|---|
| GET | `/health` | статус gateway и зависимостей |
| POST | `/submissions` | сдать работу (сохранить → проверить) |
| GET | `/submissions/{id}` | сдача + актуальный отчёт |
| POST | `/submissions/{id}/reanalyze` | повторная проверка |
| GET | `/assignments/{id}/reports` | сводка по заданию (JSON) |
| GET | `/assignments/{id}/dashboard` | сводка по заданию (HTML) |
| GET | `/reports/{id}` | отчёт со сдачей |
| GET | `/reports/{id}/card` | карточка билда (HTML) |
| GET | `/files/{id}` | скачать сданный файл |

Внутренние API (из docker-сети наружу не публикуются):

* storing: `POST /files`, `GET /files/{id}`, `GET /files/{id}/meta`, `GET /submissions/{id}`, `GET /submissions?assignment_id=`
* analysis: `POST /analyze`, `GET /reports/{id}`, `GET /reports?assignment_id=`, `GET /submissions/{id}/report`

## Роль ИИ

**Что сделал ИИ (Claude):**

* Предложил первый каркас: структуру трёх сервисов, Dockerfile'ы, docker-compose и заготовки хендлеров. Большая часть use case'ов в нём была `TODO`.
* По моему запросу (Claude Code) разобрал этот каркас с точки зрения паттернов проектирования и переписал его.
  Исправленные проблемы:
  * интерфейсы-порты лежали в инфраструктурных пакетах (`repository`, `filestore`), а сервисы
    зависели от конкретных `*storeclient.Client`, `*rules.Engine`, `*clients.StoreClient`. Теперь порты объявлены в `app`, а адаптеры их реализуют;
  * бизнес-логика жила в транспорте: валидация в `AnalyzeRequest.Validate()`, подсчёт успешных и проваленных в DTO.
    Теперь валидация в доменных конструкторах, а сводка — в `domain.BuildOverview`;
  * итоговый статус отчёта вычислял инфраструктурный «движок правил», а правила
    получали сырые байты. Теперь политика зелёного билда в `domain.NewReport`, правила работают
    с доменным `Project`, а разбор zip вынесен в адаптер;
  * в orchestrator gateway протекали HTTP-детали (`contentType` + `io.Reader` multipart-тела,
    `json.RawMessage`, HTTP-код в ошибке). Теперь оркестратор работает с доменными типами
    и `ServiceError{Kind}`, а HTTP ↔ Kind переводится только в адаптерах и транспорте;
  * `time.Now` и генерация ID не инжектировались. Теперь это порты `Clock` и `IDGenerator`, а ID — `uuid.NewV7()` из stdlib Go 1.27;
  * хранилище было только in-memory. Теперь это JSON-файлы на volume, которые переживают перезапуск;
  * дописал все `TODO`, тесты (доменные, use case'ы на фейках, архитектурный), OpenAPI, Postman и этот README.

**Что изменил я:**

* _TODO: заполнить самостоятельно — что проверили, поправили, решили иначе._
