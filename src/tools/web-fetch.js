import { z } from 'zod';
import { fetchUrl } from '../fetch/http-client.js';
import { htmlToMarkdown } from '../fetch/readability.js';
import { LruCache } from '../cache/lru.js';

const cache = new LruCache({ max: 100, ttlMs: 60 * 60 * 1000 });

function isNoStore(headers) {
  const cc = headers?.['cache-control'];
  if (!cc) return false;
  return String(cc).toLowerCase().split(',').some((d) => d.trim() === 'no-store');
}

export function registerWebFetch(server) {
  server.registerTool(
    'web_fetch',
    {
      title: 'Fetch Web Page',
      description:
        'Fetch a web page and return its main content as markdown. Use this after web_search to read a page, or to read any public URL directly. Private/LAN addresses are rejected.',
      inputSchema: {
        url: z.string().url().describe('Public HTTP(S) URL to fetch'),
        max_length: z
          .number()
          .int()
          .min(500)
          .max(100_000)
          .default(20_000)
          .describe('Max characters of markdown to return'),
      },
      annotations: {
        readOnlyHint: true,
        openWorldHint: true,
      },
    },
    async ({ url, max_length }) => {
      const cached = cache.get(url);
      if (cached) {
        const md = truncateMd(cached.markdown, max_length);
        return { content: [{ type: 'text', text: md }] };
      }

      const { statusCode, headers, html, finalUrl } = await fetchUrl(url);
      if (statusCode >= 400) {
        return {
          content: [{ type: 'text', text: `HTTP ${statusCode} from ${finalUrl}` }],
          isError: true,
        };
      }
      const md = htmlToMarkdown(html, finalUrl, max_length);
      if (!md.trim()) {
        return { content: [{ type: 'text', text: 'Page returned empty content.' }] };
      }

      if (!isNoStore(headers)) {
        const full = htmlToMarkdown(html, finalUrl, 100_000);
        cache.set(url, { markdown: full });
      }

      return { content: [{ type: 'text', text: md }] };
    }
  );
}

function truncateMd(md, maxLen) {
  if (md.length <= maxLen) return md;
  const MARK = '\n\n[…truncated]';
  const budget = maxLen - MARK.length;
  const cut = md.lastIndexOf('\n\n', budget);
  const head = cut > 0 ? md.slice(0, cut) : md.slice(0, budget);
  return head + MARK;
}
