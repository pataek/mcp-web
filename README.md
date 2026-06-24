# mcp-web

MCP-сервер с двумя инструментами для LLM-агентов: поиск в вебе и чтение страниц.

- `web_search` — поиск через [SearXNG](https://docs.searxng.org/); возвращает список
  результатов (заголовок, ссылка, сниппет) и resource-links на найденные URL.
- `web_fetch` — загрузка страницы и извлечение основного текста в Markdown
  (Readability), без меню, рекламы и скриптов.

Транспорт — [Streamable HTTP](https://modelcontextprotocol.io/specification/2025-11-25/basic/transports),
протокол MCP `2025-11-25`. Совместим с opencode, Roo Code, Cline, OpenClaw и любым
MCP-клиентом поверх HTTP.

Реализован на Go, поставляется одним статическим бинарём в distroless-образе (~13 МБ).

## Назначение

У языковой модели нет прямого доступа в интернет. MCP — стандартный способ дать
агенту инструменты и позволить ему самому решать, когда их вызывать:

- запрос «найди X» → агент вызывает `web_search` → получает список ссылок;
- запрос «прочитай страницу» → `web_fetch` → получает Markdown с основным текстом.

Альтернатива — учить каждого клиента работать с поисковым API напрямую — приводит
к дублированию одной и той же логики: разбор выдачи, чтение страниц, защита от
обращений во внутреннюю сеть. Сервер собирает это в одном месте за единым URL.

### SearXNG

SearXNG — self-hosted метапоисковик. Собственного индекса у него нет: на каждый
запрос он опрашивает Google, Brave, DuckDuckGo, Wikipedia и другие движки,
агрегирует их выдачу и отдаёт единым JSON. Преимущества — отсутствие прямой
передачи запросов в Google/Bing и управление набором движков, локалью и свежестью.

Это **внешний сервис**; в репозитории его нет намеренно. SearXNG разворачивается
отдельно (есть [официальный docker-образ](https://github.com/searxng/searxng-docker))
и может быть общим для нескольких потребителей. `web_search` обращается к нему по
адресу из `SEARXNG_URL`.

Разделение ответственности: SearXNG отвечает за поиск, mcp-web — за то, чтобы поиск
и чтение страниц стали инструментами, которые понимает MCP-агент.

## Запуск

Требуется Go 1.26+.

```bash
export SEARXNG_URL=http://localhost:8080   # адрес доступного SearXNG
make run                                   # go run, порт из .env или 3502
curl localhost:3502/health                 # {"status":"ok","proxy":false}
```

Сборка образа и деплой:

```bash
make image            # docker build → mcp-web:latest
make deploy           # docker save | ssh load на хост + docker compose up
```

`docker-compose.yaml` предназначен только для развёртывания (без `build:`). SearXNG
в нём не объявлен: сервер подключается к внешней сети `shared` и обращается к
соседнему контейнеру `searxng`. Сеть и адрес настраиваются под конкретную
инфраструктуру.

Остальные цели — `make help` (`build`, `test`, `lint`, `check`, `smoke`).

## Подключение клиента

Клиент со Streamable-HTTP транспортом обращается на `/mcp`.

opencode (`~/.config/opencode/opencode.json`):

```json
{
  "mcp": {
    "web": { "type": "remote", "url": "http://your-host:3502/mcp" }
  }
}
```

Roo Code и Cline — MCP-сервер типа `streamable-http` с тем же URL. Claude Desktop
поддерживает только stdio, поэтому требует мост
[`mcp-remote`](https://github.com/geelen/mcp-remote).

## Инструменты

### web_search

| Параметр    | Тип                | Default | |
|-------------|--------------------|---------|--|
| `query`     | string             | —       | обязательный |
| `count`     | int 1–10           | 5       | число результатов |
| `freshness` | `pd`/`pw`/`pm`/`py` | —       | day / week / month / year |
| `language`  | string             | env     | BCP-47, например `ru-RU` |
| `country`   | string             | —       | ISO-код страны, если не задан `language` |

Ответ содержит три представления одновременно: текстовый список для модели,
`structuredContent` (массив `{title, url, description}` по `outputSchema`) и
`resource_link` на каждый результат — чтобы агент вызывал `web_fetch` по готовой
ссылке, а не реконструировал URL из текста.

### web_fetch

| Параметр     | Тип             | Default | |
|--------------|-----------------|---------|--|
| `url`        | URL             | —       | обязательный |
| `max_length` | int 500–100000  | 20000   | предел длины Markdown |

Поведение:

- SSRF-проверка хоста и каждого редиректа — приватные, loopback, link-local и CGNAT
  адреса отклоняются, чтобы исключить обращение модели к внутренним сервисам;
- таймауты, ограничение ответа 5 МБ, не более 5 редиректов (цикл редиректов
  возвращается отдельной понятной ошибкой);
- при пустом результате Readability (JS-страница, заглушка) возвращаются заголовок
  и meta-description вместо пустого ответа;
- для статусов 401/403/404/429 формируется пояснение, что произошло и как
  действовать, — чтобы агент не переходил к перебору ссылок вслепую.

Оба инструмента помечены `readOnlyHint` и `openWorldHint`.

Результаты кэшируются в памяти (LRU): поиск — 10 минут / 500 ключей, страницы —
1 час / 100 ключей. Заголовок `Cache-Control: no-store` учитывается.

## Конфигурация

Параметры читаются из окружения; шаблон — `.env.example`.

| Переменная           | Default                             | |
|----------------------|-------------------------------------|--|
| `PORT`               | `8080`                              | порт внутри контейнера |
| `MCP_PORT`           | `3502`                              | порт на хосте (compose) |
| `SEARXNG_URL`        | `http://searxng:8080`               | адрес SearXNG |
| `SEARXNG_ENGINES`    | `duckduckgo,brave,wikipedia,github` | список движков |
| `SEARXNG_LANGUAGE`   | `en-US`                             | локаль по умолчанию |
| `SEARXNG_TIMEOUT_MS` | `10000`                             | таймаут запроса к SearXNG |
| `ALLOWED_ORIGINS`    | пусто                               | CSV допустимых браузерных Origin |
| `HTTPS_PROXY`        | пусто                               | исходящий прокси для `web_fetch` |
| `NO_PROXY`           | `searxng,localhost,127.0.0.1`       | исключения из прокси |

`NO_PROXY` обрабатывается стандартными средствами Go. Перечисленные домены идут в
обход прокси — это нужно для внутренних сервисов и любых хостов, которые должны
быть доступны напрямую.

Набор движков задаётся в двух местах: `SEARXNG_ENGINES` и `engines:` в конфигурации
SearXNG. Движок должен быть включён на стороне SearXNG, иначе результаты будут пустыми.

## Безопасность

Аутентификация не предусмотрена: сервис рассчитан на доверенную локальную сеть. При
публикации наружу авторизацию обеспечивает внешний reverse-proxy.

- SSRF-guard в `web_fetch` (включая редиректы) блокирует обращения к `192.168.x`,
  `127.x`, link-local и прочим внутренним адресам;
- `ALLOWED_ORIGINS` отсекает посторонние браузерные Origin (защита от
  DNS-rebinding); запросы без заголовка `Origin` (curl, не-браузерные клиенты)
  пропускаются;
- контейнер запускается под non-root с `read_only` rootfs, `cap_drop: ALL`,
  `no-new-privileges` и лимитами по памяти, CPU и числу процессов.

## Структура

```
cmd/mcp-web/        entrypoint, флаги, graceful shutdown
internal/
  config/           разбор окружения
  httpapi/          net/http: /health и /mcp, origin-check
  mcpserver/        сборка MCP-сервера, instructions
  tools/            web_search, web_fetch (схемы и обработчики)
  searxng/          клиент SearXNG
  fetch/            http-клиент, SSRF-guard, Readability → Markdown
```

Сервер построен на официальном
[go-sdk](https://github.com/modelcontextprotocol/go-sdk); жизненный цикл сессий
Streamable HTTP ведёт сам SDK. Извлечение контента —
[readeck/go-readability](https://codeberg.org/readeck/go-readability), конвертация
HTML→Markdown — [html-to-markdown](https://github.com/JohannesKaufmann/html-to-markdown).

## Ограничения

JavaScript не исполняется (headless-браузер не используется намеренно — ради
размера образа и простоты). Пагинация поиска и категории news/images не
поддерживаются. Для SPA-страниц `web_fetch` возвращает только заголовок и описание.

## Лицензия

MIT.
