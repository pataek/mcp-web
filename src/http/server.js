import { createServer } from 'node:http';
import { URL } from 'node:url';
import { PORT, PROXY } from '../config.js';
import { handleMcpRequest } from './mcp-handler.js';

export function createHttpServer() {
  return createServer(async (req, res) => {
    const url = new URL(req.url, `http://localhost:${PORT}`);

    if (url.pathname === '/mcp') {
      if (req.method === 'POST' || req.method === 'GET' || req.method === 'DELETE') {
        await handleMcpRequest(req, res);
      } else {
        res.writeHead(405).end();
      }
    } else if (url.pathname === '/health') {
      res.writeHead(200, { 'Content-Type': 'application/json' });
      res.end(JSON.stringify({ status: 'ok', proxy: !!PROXY }));
    } else {
      res.writeHead(404).end();
    }
  });
}
