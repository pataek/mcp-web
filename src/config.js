export const PROXY = process.env.HTTPS_PROXY || process.env.HTTP_PROXY || null;
export const PORT = parseInt(process.env.PORT || '8080', 10);
export const USER_AGENT =
  'Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36';

export const MAX_SESSIONS = parseInt(process.env.MAX_SESSIONS || '64', 10);

export const ALLOWED_ORIGINS = (process.env.ALLOWED_ORIGINS || '')
  .split(',')
  .map((s) => s.trim())
  .filter(Boolean);

export const SEARXNG_URL = (process.env.SEARXNG_URL || 'http://searxng:8080').replace(/\/+$/, '');

export const SEARXNG_ENGINES = (process.env.SEARXNG_ENGINES || 'duckduckgo,brave,wikipedia,github')
  .split(',')
  .map((s) => s.trim())
  .filter(Boolean);

export const SEARXNG_LANGUAGE = process.env.SEARXNG_LANGUAGE || 'en-US';
export const SEARXNG_TIMEOUT_MS = parseInt(process.env.SEARXNG_TIMEOUT_MS || '10000', 10);
