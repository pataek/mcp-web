import { request } from 'undici';
import { SEARXNG_URL, SEARXNG_ENGINES, SEARXNG_LANGUAGE, SEARXNG_TIMEOUT_MS } from '../config.js';

const FRESHNESS_MAP = {
  pd: 'day',
  pw: 'week',
  pm: 'month',
  py: 'year',
};

export async function searchSearxng(query, opts = {}) {
  const { count = 5, language, country, freshness } = opts;

  const url = new URL('/search', SEARXNG_URL);
  url.searchParams.set('q', query);
  url.searchParams.set('format', 'json');
  url.searchParams.set('categories', 'general');

  if (SEARXNG_ENGINES.length > 0) {
    url.searchParams.set('engines', SEARXNG_ENGINES.join(','));
  }

  const lang = (language || SEARXNG_LANGUAGE || '').trim();
  if (lang) {
    url.searchParams.set('language', lang);
  } else if (country && country.toUpperCase() !== 'ALL') {
    url.searchParams.set('language', `en-${country.toUpperCase()}`);
  }

  if (freshness) {
    const mapped = FRESHNESS_MAP[freshness.toLowerCase()];
    if (mapped) url.searchParams.set('time_range', mapped);
  }

  const { statusCode, body } = await request(url.toString(), {
    method: 'GET',
    headers: { Accept: 'application/json' },
    headersTimeout: SEARXNG_TIMEOUT_MS,
    bodyTimeout: SEARXNG_TIMEOUT_MS,
  });

  if (statusCode !== 200) {
    const text = await body.text().catch(() => '');
    throw new Error(`SearXNG HTTP ${statusCode}: ${text.slice(0, 200)}`);
  }

  const data = await body.json();
  const results = Array.isArray(data?.results) ? data.results : [];
  return results.slice(0, count).map((r) => ({
    title: r.title ?? '',
    url: r.url ?? '',
    description: r.content ?? '',
  }));
}
