import { McpServer } from '@modelcontextprotocol/sdk/server/mcp.js';
import { registerWebSearch } from '../tools/web-search.js';
import { registerWebFetch } from '../tools/web-fetch.js';
import { INSTRUCTIONS } from './instructions.js';

export function createMcpServer() {
  const server = new McpServer(
    {
      name: 'mcp-web',
      version: '1.0.0',
    },
    {
      instructions: INSTRUCTIONS,
    }
  );
  registerWebSearch(server);
  registerWebFetch(server);
  return server;
}
