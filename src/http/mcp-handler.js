import { StreamableHTTPServerTransport } from '@modelcontextprotocol/sdk/server/streamableHttp.js';
import { isInitializeRequest } from '@modelcontextprotocol/sdk/types.js';
import { randomUUID } from 'node:crypto';
import { createMcpServer } from '../mcp/server.js';
import { MAX_SESSIONS, ALLOWED_ORIGINS } from '../config.js';

const MAX_BODY_BYTES = 1_000_000;

// Map preserves insertion order → oldest is first. On access we re-insert to refresh LRU.
const transports = new Map();

function originAllowed(origin) {
  if (ALLOWED_ORIGINS.length === 0) return true;
  if (!origin) return true; // non-browser clients (curl, MCP stdio bridges)
  return ALLOWED_ORIGINS.includes(origin);
}

function sendJson(res, code, payload) {
  res.writeHead(code, { 'Content-Type': 'application/json' });
  res.end(JSON.stringify(payload));
}

function readJsonBody(req) {
  return new Promise((resolve, reject) => {
    const chunks = [];
    let size = 0;
    req.on('data', (chunk) => {
      size += chunk.length;
      if (size > MAX_BODY_BYTES) {
        reject(new Error('Body too large'));
        req.destroy();
        return;
      }
      chunks.push(chunk);
    });
    req.on('end', () => {
      if (size === 0) return resolve(undefined);
      try {
        resolve(JSON.parse(Buffer.concat(chunks).toString('utf8')));
      } catch (e) {
        reject(e);
      }
    });
    req.on('error', reject);
  });
}

function touch(sid) {
  const t = transports.get(sid);
  if (!t) return null;
  transports.delete(sid);
  transports.set(sid, t);
  return t;
}

function evictOldest() {
  const oldestSid = transports.keys().next().value;
  if (!oldestSid) return;
  const t = transports.get(oldestSid);
  transports.delete(oldestSid);
  try {
    t.close();
  } catch {
    // ignore
  }
}

async function createSession(req, res, body) {
  if (transports.size >= MAX_SESSIONS) evictOldest();

  const transport = new StreamableHTTPServerTransport({
    sessionIdGenerator: () => randomUUID(),
    onsessioninitialized: (sid) => {
      transports.set(sid, transport);
    },
  });
  transport.onclose = () => {
    if (transport.sessionId) transports.delete(transport.sessionId);
  };
  const server = createMcpServer();
  await server.connect(transport);
  await transport.handleRequest(req, res, body);
}

export async function handleMcpRequest(req, res) {
  if (!originAllowed(req.headers.origin)) {
    return sendJson(res, 403, { error: 'Origin not allowed' });
  }

  const sid = req.headers['mcp-session-id'];

  if (req.method === 'DELETE') {
    if (!sid) return sendJson(res, 400, { error: 'Missing mcp-session-id' });
    const t = transports.get(sid);
    if (!t) return sendJson(res, 404, { error: 'Session not found' });
    transports.delete(sid);
    try {
      await t.close();
    } catch {
      // ignore
    }
    res.writeHead(204).end();
    return;
  }

  if (req.method === 'GET') {
    if (!sid) return sendJson(res, 400, { error: 'Missing mcp-session-id' });
    const t = touch(sid);
    if (!t) return sendJson(res, 404, { error: 'Session not found' });
    return t.handleRequest(req, res);
  }

  // POST
  let body;
  try {
    body = await readJsonBody(req);
  } catch (e) {
    return sendJson(res, 400, { error: `Bad JSON: ${e.message}` });
  }

  if (sid) {
    const t = touch(sid);
    if (!t) return sendJson(res, 404, { error: 'Session not found' });
    return t.handleRequest(req, res, body);
  }

  if (!isInitializeRequest(body)) {
    return sendJson(res, 400, {
      error: 'Missing mcp-session-id (only initialize is allowed without one)',
    });
  }

  await createSession(req, res, body);
}
