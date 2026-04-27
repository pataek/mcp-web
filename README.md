# mcp-web

Локальный MCP-сервер с двумя инструментами для LLM-клиентов:

- **`web_search`** — поиск в интернете через [SearXNG](https://docs.searxng.org/)
  (DuckDuckGo / Brave / Wikipedia / GitHub и др.). Возвращает список
  `{title, url, description}`.
- **`web_fetch`** — загрузка страницы и превращение её в чистый Markdown
  через [Readability](https://github.com/mozilla/readability) + Turndown.

Подключается к [opencode](https://github.com/opencode-ai/opencode), Roo Code,
Cline и любому другому MCP-клиенту по [Streamable HTTP](https://modelcontextprotocol.io/specification/draft/basic/transports#streamable-http).

Запускается в Docker одной командой. SearXNG поднимается рядом — внешние сервисы
не нужны.

---

## Что это и зачем

LLM (Claude, GPT-4 и т.п.) не имеют прямого доступа в интернет. **Model Context
Protocol (MCP)** — это стандартный способ дать модели «инструменты»: маленькие
HTTP-функции, которые она может вызвать.

`mcp-web` — такой набор инструментов, упакованный в один сервер:

- LLM просит «найди в интернете X» → клиент дёргает `web_search` → получает
  список ссылок.
- LLM просит «прочитай вот эту страницу» → клиент дёргает `web_fetch` →
  получает чистый Markdown без меню, рекламы и баннеров.

Поиск идёт через **SearXNG** — мета-поисковик, который агрегирует результаты
с DuckDuckGo, Brave, Wikipedia и т.д. без передачи ваших данных Google/Bing.

---

## Быстрый старт

Нужны только `docker` (с плагином `compose`) и `make`.

```bash
git clone https://github.com/<you>/mcp-web.git
cd mcp-web
make init      # создаст .env и searxng/settings.yml, сгенерирует секретный ключ
make up        # поднимет mcp-web + searxng
make health    # → {"status":"ok","proxy":false}
```

Сервер слушает на `http://localhost:3000/mcp` (порт настраивается через
`MCP_PORT` в `.env`).

Полный список команд: `make help`.

---

## Подключение к MCP-клиенту

Любой клиент, поддерживающий **Streamable HTTP** транспорт, ходит на `/mcp`.

### opencode

`~/.config/opencode/opencode.json`:

```json
{
  "mcp": {
    "web": {
      "type": "remote",
      "url": "http://localhost:3000/mcp"
    }
  }
}
```

### Roo Code / Cline (VS Code)

В настройках MCP добавьте сервер с типом `streamable-http` и URL
`http://localhost:3000/mcp`.

### Claude Desktop

Claude Desktop пока поддерживает только stdio-транспорт «из коробки» — для
HTTP-MCP используйте мост вроде [`mcp-remote`](https://github.com/geelen/mcp-remote).

---

## Архитектура

```
┌─────────────────┐  POST /mcp  ┌─────────────────────────────────────┐
│  MCP-клиент     │────────────▶│  mcp-web (Node.js, Streamable HTTP) │
│  (LLM, IDE,     │◀────────────│                                     │
│   терминал)     │   SSE       │  ┌──────────────┐ ┌──────────────┐  │
└─────────────────┘             │  │  web_search  │ │  web_fetch   │  │
                                │  │  + LRU кэш   │ │  + LRU кэш   │  │
                                │  └──────┬───────┘ └──────┬───────┘  │
                                │         │                │          │
                                └─────────┼────────────────┼──────────┘
                                          │                │
                                          ▼                ▼
                                 ┌────────────────┐  ┌──────────────┐
                                 │    SearXNG     │  │   Интернет   │
                                 │ (контейнер     │  │  (через      │
                                 │  рядом)        │  │  HTTPS_PROXY │
                                 │                │  │  если задан) │
                                 └───────┬────────┘  └──────┬───────┘
                                         │                  │
                                         ▼                  ▼
                                 (DDG/Brave/Wiki/    HTML → Readability
                                  GitHub → JSON)     → turndown
                                                     → Markdown
```

### Поток `web_search`

1. Клиент: `tools/call web_search { query, count, freshness?, language?, country? }`.
2. Кэш-ключ = все аргументы. LRU 500 записей, TTL 10 минут.
3. Промах кэша → SearXNG `/search?format=json` с движками из `SEARXNG_ENGINES`.
4. Ответ — пронумерованный список `[1] title / description / url`.

### Поток `web_fetch`

1. Клиент: `tools/call web_fetch { url, max_length? }`.
2. Кэш-ключ = URL. LRU 100 записей, TTL 1 час. `Cache-Control: no-store`
   уважается — такие ответы не кэшируются.
3. **SSRF-guard**: `dns.lookup` → если IP попадает в private/loopback/link-local
   диапазон — запрос блокируется.
4. `undici.request` (с `ProxyAgent`, если задан `HTTPS_PROXY`); таймауты,
   `maxResponseSize=5MB`, ≤5 редиректов; ручная распаковка gzip/br/deflate.
5. HTML → `linkedom` → `@mozilla/readability` → `turndown` → Markdown,
   обрезанный по `max_length` (по абзацам, с маркером `[…truncated]`).

### MCP lifecycle

- `POST /mcp` без `Mcp-Session-Id` и без `initialize` → 400.
- `POST /mcp` с `initialize` → создаётся `StreamableHTTPServerTransport` +
  `McpServer` per-сессия, в ответе `Mcp-Session-Id`.
- `GET /mcp` (server→client SSE), `DELETE /mcp` — стандарт спеки.
- LRU сессий: при переполнении (`MAX_SESSIONS`) старейшая закрывается.
- Если задан `ALLOWED_ORIGINS` — браузерные запросы вне списка получают 403
  (защита от DNS-rebinding). Запросы без `Origin` (curl, не-браузерные клиенты)
  пропускаются.

---

## Инструменты — параметры

### `web_search`

| Параметр    | Тип             | Default | Описание                                                                |
|-------------|-----------------|---------|-------------------------------------------------------------------------|
| `query`     | string          | —       | Поисковый запрос (обязательный).                                        |
| `count`     | int 1..10       | 5       | Сколько результатов вернуть.                                            |
| `freshness` | `pd`/`pw`/`pm`/`py` | —   | Свежесть: day / week / month / year.                                    |
| `language`  | string          | env     | BCP-47 locale, напр. `ru-RU`. По умолчанию — `SEARXNG_LANGUAGE`.        |
| `country`   | string          | —       | ISO-код страны.                                                         |

### `web_fetch`

| Параметр     | Тип        | Default | Описание                                                |
|--------------|------------|---------|---------------------------------------------------------|
| `url`        | URL        | —       | Полный URL страницы.                                    |
| `max_length` | int 500..100000 | 20000 | Максимальная длина возвращаемого Markdown в символах. |

Оба инструмента помечены `readOnlyHint: true`, `openWorldHint: true` —
клиент видит их как безопасные read-only.

---

## Конфигурация

Все переменные читаются из окружения. Шаблон — `.env.example`.

| Переменная           | Default                                  | Зачем                                              |
|----------------------|------------------------------------------|----------------------------------------------------|
| `MCP_PORT`           | `3000`                                   | Порт на хосте (внутри контейнера всегда `8080`).   |
| `SEARXNG_URL`        | `http://searxng:8080`                    | Адрес SearXNG. В compose это сосед-контейнер.     |
| `SEARXNG_ENGINES`    | `duckduckgo,brave,wikipedia,github`      | Какие движки использовать.                         |
| `SEARXNG_LANGUAGE`   | `en-US`                                  | Локаль по умолчанию.                               |
| `SEARXNG_TIMEOUT_MS` | `10000`                                  | Таймаут на запрос к SearXNG.                       |
| `MAX_SESSIONS`       | `64`                                     | Размер LRU MCP-сессий.                             |
| `ALLOWED_ORIGINS`    | пусто                                    | CSV доменов для браузерных Origin (DNS-rebinding). |
| `HTTPS_PROXY`        | пусто                                    | Исходящий HTTPS-прокси для `web_fetch`.            |

Чтобы поменять список движков — правьте *одновременно* `SEARXNG_ENGINES`
в `.env` и блок `engines:` в `searxng/settings.yml` (нужный движок должен быть
включён на стороне SearXNG).

---

## Безопасность

- Контейнер крутится под non-root, `read_only` rootfs, `cap_drop: ALL`,
  `no-new-privileges`, лимиты по памяти/CPU/PIDs.
- **Auth нет.** Подразумевается домашняя/локальная сеть. Если выставляете
  наружу — поставьте reverse-proxy с авторизацией.
- **SSRF-guard** в `web_fetch` режет приватные диапазоны (RFC1918, loopback,
  link-local, CGNAT, IPv6 ULA/link-local) после DNS-резолва — чтобы LLM
  случайно не вычитала содержимое внутреннего сервиса.
- `ALLOWED_ORIGINS` — защита от DNS-rebinding. Для браузерных клиентов
  обязательно перечислите ваш origin.

---

## Структура репо

```
src/
  index.js              entrypoint
  config.js             env → константы
  http/
    server.js           node:http, роуты /health и /mcp
    mcp-handler.js      MCP lifecycle, Origin-check, LRU сессий
  mcp/
    server.js           McpServer + instructions + registerTool
    instructions.js     текст «когда звать что»
  tools/
    web-search.js       zod-схема → backends/searxng + LRU
    web-fetch.js        zod-схема → fetch/http-client + readability + LRU
  backends/
    searxng.js          undici, engines/freshness/language
  fetch/
    http-client.js      undici Agent/ProxyAgent + декомпрессия
    ssrf-guard.js       dns.lookup + private-range check
    readability.js      linkedom + Readability + turndown → markdown
  cache/
    lru.js              Map-based LRU + TTL

searxng/
  settings.yml.example  шаблон конфигурации SearXNG
docker-compose.yaml     mcp-web + searxng
Dockerfile              multi-stage, node:22-alpine
Makefile                init / up / down / logs / health / smoke
```

---

## Лицензия

MIT.
