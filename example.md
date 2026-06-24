# Жизненный цикл запроса

Разбор того, что происходит между MCP-клиентом и `mcp-web` для двух сценариев:
поиск и чтение страницы. Дополнение к [README.md](./README.md).

## Сценарий 1: `web_search`

Модель получает задачу «найди X» и вызывает инструмент `web_search` вместо того,
чтобы самостоятельно обращаться к поисковику.

### Sequence diagram

```mermaid
sequenceDiagram
    participant C as MCP-клиент (LLM)
    participant S as mcp-web (Streamable HTTP)
    participant T as web_search
    participant X as SearXNG

    Note over C,S: Фаза 1 — инициализация сессии
    C->>S: POST /mcp (initialize)
    S-->>C: 200 OK + Mcp-Session-Id

    Note over C,S: Фаза 2 — вызов инструмента
    C->>S: POST /mcp (tools/call web_search) + Mcp-Session-Id
    S->>S: валидация аргументов по JSON-схеме (SDK)
    S->>T: handler(ctx, input)

    alt Cache hit (LRU)
        T-->>S: cached results
    else Cache miss
        T->>X: GET /search?format=json&q=…
        X-->>T: JSON {results: [{title, url, content}, …]}
    end

    T->>T: text + structuredContent + resource_links
    S-->>C: 200 OK (SSE) — content[] + structuredContent
```

Жизненный цикл сессии Streamable HTTP (создание, `Mcp-Session-Id`, завершение)
ведёт сам SDK; обработчик инструмента получает уже разобранные и проверенные по
схеме аргументы.

### Что летит по сети

**1. Запрос клиента:**

```json
{
  "jsonrpc": "2.0",
  "id": 42,
  "method": "tools/call",
  "params": {
    "name": "web_search",
    "arguments": { "query": "tokio rust runtime", "count": 3 }
  }
}
```

Перед вызовом обработчика SDK валидирует аргументы по объявленной схеме
(`count` 1–10, `freshness` ∈ {pd,pw,pm,py} и т.д.); неверные значения
отклоняются как ошибка инструмента.

**2. Запрос к SearXNG** (отдельный HTTP-клиент без прокси — это внутренний сервис):

```
GET http://searxng:8080/search?format=json&categories=general
   &q=tokio+rust+runtime
   &engines=duckduckgo,brave,wikipedia,github&language=en-US
```

При заданном `freshness` добавляется `time_range` (`pd→day`, `pw→week`,
`pm→month`, `py→year`).

**3. SearXNG возвращает JSON; берётся `results[].{title,url,content}`.**

**4. Ответ клиенту** — три представления одновременно:

```json
{
  "jsonrpc": "2.0",
  "id": 42,
  "result": {
    "content": [
      { "type": "text", "text": "[1] Tokio…\n…\n[2] tokio - crates.io\n…" },
      { "type": "resource_link", "uri": "https://tokio.rs/",
        "name": "Tokio — An async runtime for Rust", "mimeType": "text/html" }
    ],
    "structuredContent": {
      "results": [
        { "title": "Tokio — An async runtime for Rust",
          "url": "https://tokio.rs/",
          "description": "Tokio is an asynchronous runtime…" }
      ]
    }
  }
}
```

Текстовый блок — для модели; `structuredContent` (по `outputSchema`) — для
программного разбора; `resource_link` на каждый результат — чтобы агент вызвал
`web_fetch` по готовой ссылке, а не реконструировал URL.

Результаты кэшируются в памяти (LRU, 10 минут / 500 ключей; ключ — все аргументы).

## Сценарий 2: `web_fetch`

Модель получает ссылку и хочет её содержимое.

### Sequence diagram

```mermaid
sequenceDiagram
    participant C as MCP-клиент
    participant S as mcp-web
    participant T as web_fetch
    participant G as SSRF-guard
    participant W as Веб-страница

    C->>S: POST /mcp (tools/call web_fetch { url })
    S->>T: handler(ctx, { url, max_length })

    alt Cache hit (LRU)
        T-->>S: cached markdown
    else Cache miss
        T->>G: резолв хоста, проверка диапазонов
        alt IP private/loopback/link-local/CGNAT
            T-->>S: error: SSRF blocked
        else Публичный IP
            T->>W: GET url (ProxyFromEnvironment; домены из NO_PROXY — напрямую)
            Note over T,W: SSRF-проверка повторяется на каждом редиректе
            W-->>T: HTML (≤5 МБ, ≤5 редиректов, gzip распакован)
            T->>T: Readability → Markdown (фолбэк: title + meta description)
        end
    end

    T-->>S: tool result (markdown)
    S-->>C: 200 OK (SSE) — content[]
```

### Этапы внутри `web_fetch`

| Шаг          | Что делает                                                                 |
|--------------|---------------------------------------------------------------------------|
| LRU lookup   | Ключ = url. TTL 1 час. `Cache-Control: no-store` не кэшируется.            |
| SSRF-guard   | Резолв хоста через DNS; отказ при `127/8`, `10/8`, `172.16/12`, `192.168/16`, `169.254/16`, `100.64/10`, IPv6 ULA/link-local. Проверяется и каждый редирект-хоп. |
| HTTP-запрос  | `net/http`: `ResponseHeaderTimeout` 10 с, общий таймаут 20 с, ответ ≤ 5 МБ, ≤ 5 редиректов (цикл → отдельная ошибка). Прокси — из `HTTP(S)_PROXY`/`NO_PROXY`. |
| Декомпрессия | gzip распаковывается прозрачно (`Accept-Encoding` не выставляется вручную). |
| Readability  | Парсинг HTML → извлечение основного текста (убираются навигация, реклама, footer) → конвертация в Markdown. |
| Fallback     | Если читаемого контента нет (SPA/заглушка) — возвращаются заголовок и meta description. |
| Truncate     | Обрезка по границам абзацев (`\n\n`) до `max_length`, маркер `[…truncated]`. |

**Вход:**

```json
{
  "method": "tools/call",
  "params": {
    "name": "web_fetch",
    "arguments": { "url": "https://example.com/", "max_length": 3000 }
  }
}
```

**Выход:**

```json
{
  "result": {
    "content": [
      { "type": "text", "text": "# Example Domain\n\nSource: https://example.com/\n\nThis domain is for use…" }
    ]
  }
}
```

При HTTP-статусе ≥ 400 результат помечается `isError: true` с пояснением
(`401/403` — доступ закрыт, `404` — страница не найдена, `429` — лимит), чтобы
модель не переходила к перебору ссылок вслепую. Цикл редиректов возвращается
отдельной понятной ошибкой.

## Важные нюансы

- **Сессии ведёт SDK.** Жизненный цикл Streamable HTTP (создание сессии,
  `Mcp-Session-Id`, завершение) обрабатывает официальный go-sdk.
- **SSE на стороне ответа.** Тело ответа — `text/event-stream`; даже короткие
  ответы приходят одним SSE-фреймом.
- **Кэш внутрипроцессный.** При рестарте контейнера теряется — без Redis и диска,
  намеренно, чтобы не плодить движущиеся части.
- **Маршрутизация прокси детерминирована.** Решает сервер по `NO_PROXY`, а не
  модель: перечисленные домены идут напрямую, остальное — через прокси.
- **Без аутентификации.** Сервис рассчитан на доверенную сеть; для внешнего
  доступа авторизацию выполняет внешний reverse-proxy.
