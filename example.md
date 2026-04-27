# Жизненный цикл запроса

Подробный разбор того, что происходит между MCP-клиентом и `mcp-web` для
двух типичных сценариев: поиск и чтение страницы. Дополнение к
[README.md](./README.md).

---

## Сценарий 1: `web_search` — найти что-то в интернете

LLM получила задачу «найди новости про X». Вместо того чтобы пытаться
самой ходить в Google, она вызывает MCP-инструмент `web_search`.

### Sequence diagram

```mermaid
sequenceDiagram
    participant C as MCP-клиент (LLM)
    participant S as mcp-web
    participant H as Session manager
    participant T as web_search
    participant X as SearXNG

    Note over C,S: Фаза 1 — инициализация сессии
    C->>S: POST /mcp (initialize)
    S->>H: создать сессию
    H-->>C: 200 OK + Mcp-Session-Id

    Note over C,S: Фаза 2 — вызов инструмента
    C->>S: POST /mcp (tools/call web_search) + Mcp-Session-Id
    S->>H: найти сессию
    H->>T: execute({ query, count })

    alt Cache hit
        T-->>S: cached text
    else Cache miss
        T->>X: GET /search?format=json&q=…
        X-->>T: JSON [{title, url, description}, …]
        T->>T: формат → пронумерованный список
    end

    T-->>S: tool result
    S-->>C: 200 OK (SSE) — content[]
```

### Что летит по сети

**1. Запрос клиента → серверу:**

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

**2. Запрос к SearXNG:**

```
GET http://searxng:8080/search?format=json&q=tokio+rust+runtime
   &engines=duckduckgo,brave,wikipedia,github&language=en-US
```

**3. SearXNG возвращает массив:**

```json
[
  { "title": "Tokio - An async runtime for Rust",
    "url": "https://tokio.rs/",
    "content": "Tokio is an asynchronous runtime…" },
  …
]
```

**4. mcp-web собирает результат в текст:**

```
[1] Tokio - An async runtime for Rust
https://tokio.rs/
Tokio is an asynchronous runtime…

[2] tokio - crates.io
…
```

**5. Ответ клиенту:**

```json
{
  "jsonrpc": "2.0",
  "id": 42,
  "result": {
    "content": [
      { "type": "text", "text": "[1] Tokio…\n\n[2] tokio - crates.io\n…" }
    ]
  }
}
```

---

## Сценарий 2: `web_fetch` — прочитать конкретную страницу

LLM увидела ссылку и хочет её содержимое.

### Sequence diagram

```mermaid
sequenceDiagram
    participant C as MCP-клиент
    participant S as mcp-web
    participant T as web_fetch
    participant G as SSRF-guard
    participant W as Веб-страница

    C->>S: POST /mcp (tools/call web_fetch { url })
    S->>T: execute({ url, max_length })

    alt Cache hit
        T-->>S: cached markdown
    else Cache miss
        T->>G: dns.lookup(host)
        G-->>T: IP
        alt IP в private/loopback/link-local
            T-->>S: error: SSRF blocked
        else Публичный IP
            T->>W: GET url (через ProxyAgent, если HTTPS_PROXY задан)
            W-->>T: HTML (gzip/br/deflate, до 5 MB, ≤5 редиректов)
            T->>T: linkedom → Readability → turndown → markdown
            T->>T: truncate до max_length по абзацам
        end
    end

    T-->>S: tool result (markdown)
    S-->>C: 200 OK (SSE) — content[]
```

### Что превращается во что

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

**Этапы внутри `web_fetch`:**

| Шаг                | Что делает                                                          |
|--------------------|---------------------------------------------------------------------|
| LRU lookup         | Ключ = url. TTL 1 час. Cache-Control: no-store не кэшируется.       |
| SSRF-guard         | `dns.lookup` → если IP в `127/8`, `10/8`, `172.16/12`, `192.168/16`, `169.254/16`, `100.64/10`, IPv6 ULA/link-local — отказ. |
| `undici.request`   | `headersTimeout=10s`, `bodyTimeout=15s`, `maxResponseSize=5MB`. Через `ProxyAgent`, если задан `HTTPS_PROXY`. |
| Декомпрессия       | gzip / brotli / deflate распаковываются вручную (`undici.request` это не делает сам). |
| Readability        | `linkedom.parseHTML(html).document` → `@mozilla/readability` извлекает «основной текст», убирая навигацию, баннеры, footer. |
| Turndown           | DOM → Markdown. `<script>`, `<style>`, `<iframe>`, `<svg>` удаляются. |
| Truncate           | Режется по `\n\n`-границам до `max_length`, добавляется `[…truncated]` если срезали. |

**Выход:**

```json
{
  "result": {
    "content": [
      { "type": "text",
        "text": "# Example Domain\n\nThis domain is for use…" }
    ]
  }
}
```

При HTTP-статусе ≥ 400 в результате выставляется `isError: true`, но
содержимое всё равно отдаётся (LLM может решить, что делать дальше).

---

## Важные нюансы

- **MCP-сессии — per-client.** На каждое `initialize` создаётся отдельный
  `McpServer` (SDK не разрешает делить один `Server` между транспортами).
- **SSE на стороне ответа.** Тело ответа — `text/event-stream`. Это
  единственный способ для streaming-инструментов в Streamable HTTP, так что
  даже короткие ответы приходят как один SSE-frame.
- **Кэш — внутрипроцессный.** При рестарте контейнера кэш теряется. Нет
  Redis, нет диска — намеренно, чтобы не плодить движущиеся части.
- **Без auth.** Сервер рассчитан на доверенную (домашнюю/локальную) сеть.
  Для внешнего деплоя поставьте reverse-proxy с авторизацией перед `/mcp`.
