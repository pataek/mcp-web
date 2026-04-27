import dns from 'node:dns/promises';
import { isIP } from 'node:net';

// IPv4 private/loopback/link-local/multicast ranges (CIDR).
const V4_RANGES = [
  ['127.0.0.0', 8],   // loopback
  ['10.0.0.0', 8],    // RFC1918
  ['172.16.0.0', 12], // RFC1918
  ['192.168.0.0', 16],// RFC1918
  ['169.254.0.0', 16],// link-local
  ['100.64.0.0', 10], // CGNAT
  ['224.0.0.0', 4],   // multicast
  ['0.0.0.0', 8],     // "this network"
];

function v4ToInt(ip) {
  return ip.split('.').reduce((acc, o) => (acc << 8) + parseInt(o, 10), 0) >>> 0;
}

function isV4Blocked(ip) {
  const ipInt = v4ToInt(ip);
  for (const [base, bits] of V4_RANGES) {
    const mask = bits === 0 ? 0 : (0xffffffff << (32 - bits)) >>> 0;
    if ((ipInt & mask) === (v4ToInt(base) & mask)) return true;
  }
  return false;
}

function isV6Blocked(ip) {
  const low = ip.toLowerCase();
  if (low === '::' || low === '::1') return true;

  // IPv4-mapped ::ffff:a.b.c.d
  const m = low.match(/^::ffff:(\d+\.\d+\.\d+\.\d+)$/);
  if (m && isV4Blocked(m[1])) return true;

  const firstHex = low.split(':')[0] || '0';
  const g = parseInt(firstHex, 16);
  if (g >= 0xfe80 && g <= 0xfebf) return true; // fe80::/10 link-local
  if ((g & 0xfe00) === 0xfc00) return true;    // fc00::/7 unique-local
  if ((g & 0xff00) === 0xff00) return true;    // ff00::/8 multicast
  return false;
}

export function isBlockedIp(ip) {
  const kind = isIP(ip);
  if (kind === 4) return isV4Blocked(ip);
  if (kind === 6) return isV6Blocked(ip);
  return true; // not an IP → refuse
}

export async function assertPublicHostname(hostname) {
  // Literal IP in URL — check it directly.
  if (isIP(hostname)) {
    if (isBlockedIp(hostname)) {
      throw new Error(`SSRF blocked: ${hostname} is a private/loopback/link-local address`);
    }
    return;
  }
  if (hostname === 'localhost') {
    throw new Error('SSRF blocked: localhost');
  }
  const addrs = await dns.lookup(hostname, { all: true });
  if (addrs.length === 0) {
    throw new Error(`DNS resolution failed for ${hostname}`);
  }
  for (const { address } of addrs) {
    if (isBlockedIp(address)) {
      throw new Error(`SSRF blocked: ${hostname} resolves to private IP ${address}`);
    }
  }
}
