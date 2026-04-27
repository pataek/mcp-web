import { Agent, ProxyAgent, interceptors, request } from 'undici';
import zlib from 'node:zlib';
import { PROXY, USER_AGENT } from '../config.js';
import { assertPublicHostname } from './ssrf-guard.js';

const HEADERS_TIMEOUT = 10_000;
const BODY_TIMEOUT = 15_000;
const MAX_RESPONSE_SIZE = 5 * 1024 * 1024;
const MAX_REDIRECTIONS = 5;

const baseDispatcher = PROXY
  ? new ProxyAgent({
      uri: PROXY,
      headersTimeout: HEADERS_TIMEOUT,
      bodyTimeout: BODY_TIMEOUT,
      maxResponseSize: MAX_RESPONSE_SIZE,
    })
  : new Agent({
      headersTimeout: HEADERS_TIMEOUT,
      bodyTimeout: BODY_TIMEOUT,
      maxResponseSize: MAX_RESPONSE_SIZE,
    });

const dispatcher = baseDispatcher.compose(
  interceptors.redirect({ maxRedirections: MAX_REDIRECTIONS })
);

export async function fetchUrl(targetUrl) {
  const u = new URL(targetUrl);
  if (u.protocol !== 'http:' && u.protocol !== 'https:') {
    throw new Error(`Unsupported protocol: ${u.protocol}`);
  }

  // SSRF check on the URL hostname. Literal private IP or `localhost` is
  // rejected before we hand the request to proxy/dispatcher. Rebinding attacks
  // behind a proxy we can't stop from here.
  await assertPublicHostname(u.hostname);

  const { statusCode, headers, body } = await request(targetUrl, {
    method: 'GET',
    dispatcher,
    maxRedirections: MAX_REDIRECTIONS,
    headers: {
      'User-Agent': USER_AGENT,
      Accept: 'text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8',
      'Accept-Encoding': 'gzip, deflate, br',
      'Accept-Language': 'en-US,en;q=0.9',
    },
  });

  const html = await decompressToString(body, headers['content-encoding']);
  return { statusCode, headers, html, finalUrl: targetUrl };
}

async function decompressToString(body, encoding) {
  const enc = (encoding || '').toLowerCase();
  let stream = body;
  if (enc === 'gzip' || enc === 'x-gzip') stream = body.pipe(zlib.createGunzip());
  else if (enc === 'deflate') stream = body.pipe(zlib.createInflate());
  else if (enc === 'br') stream = body.pipe(zlib.createBrotliDecompress());
  const chunks = [];
  for await (const c of stream) chunks.push(c);
  return Buffer.concat(chunks).toString('utf8');
}
