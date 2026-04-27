import { z } from 'zod';
import { searchSearxng } from '../backends/searxng.js';
import { LruCache } from '../cache/lru.js';

const cache = new LruCache({ max: 500, ttlMs: 10 * 60 * 1000 });

function cacheKey({ query, count, freshness, language, country }) {
  return JSON.stringify([query, count, freshness ?? '', language ?? '', country ?? '']);
}

export function registerWebSearch(server) {
  server.registerTool(
    'web_search',
    {
      title: 'Web Search',
      description:
        'Search the internet via SearXNG and return a list of results (title, url, description). Use this to find current information, docs, or articles. To read a page, follow up with web_fetch.',
      inputSchema: {
        query: z.string().min(1).max(400).describe('Search query in natural language'),
        count: z.number().int().min(1).max(10).default(5).describe('Number of results (1-10)'),
        freshness: z
          .enum(['pd', 'pw', 'pm', 'py'])
          .optional()
          .describe('Time filter: pd=day, pw=week, pm=month, py=year'),
        language: z
          .string()
          .optional()
          .describe("ISO language tag, e.g. 'en-US', 'ru-RU'"),
        country: z
          .string()
          .optional()
          .describe("2-letter country code, e.g. 'US', 'DE'; ignored if language is set"),
      },
      annotations: {
        readOnlyHint: true,
        openWorldHint: true,
      },
    },
    async ({ query, count, freshness, language, country }) => {
      const key = cacheKey({ query, count, freshness, language, country });
      let results = cache.get(key);
      if (!results) {
        results = await searchSearxng(query, { count, freshness, language, country });
        if (results.length > 0) cache.set(key, results);
      }
      if (results.length === 0) {
        return { content: [{ type: 'text', text: 'No results found.' }] };
      }
      const text = results
        .map((r, i) => `[${i + 1}] ${r.title}\n${r.description}\n${r.url}`)
        .join('\n\n');
      return { content: [{ type: 'text', text }] };
    }
  );
}
