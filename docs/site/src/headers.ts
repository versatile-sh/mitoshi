import { createHash } from 'node:crypto';

export const immutableCache = 'public, max-age=31536000, immutable';
export const revalidateCache = 'public, max-age=300, must-revalidate';

/** What Cloudflare keeps of a path, read only by its edge: pages, data and media for a day since every deploy purges the host; a missing page a minute, so a deploy that adds it shows at once. */
export function edgeCache(path: string, status: number): string | null {
  if (path.startsWith('/assets/')) return null;
  return status === 200 ? 'public, max-age=86400, stale-while-revalidate=86400' : 'public, max-age=60';
}

export const securityHeaders: Record<string, string> = {
  'strict-transport-security': 'max-age=31536000; includeSubDomains',
  'x-content-type-options': 'nosniff',
  'x-frame-options': 'DENY',
  'referrer-policy': 'strict-origin-when-cross-origin',
  'permissions-policy': 'accelerometer=(), camera=(), geolocation=(), gyroscope=(), microphone=(), payment=(), usb=()',
  'cross-origin-opener-policy': 'same-origin',
};

const inlineStyle = /<style[^>]*>([\s\S]*?)<\/style>/g;
const inlineScript = /<script(?![^>]*\ssrc=)(?![^>]*type="application\/ld\+json")[^>]*>([\s\S]*?)<\/script>/g;

/** The Content-Security-Policy of one prerendered page: the site's own files only, plus the hashes of the page's inline scripts and styles. */
export function csp(html: string): string {
  const hashes = [...new Set([...html.matchAll(inlineScript)].map((m) => `'sha256-${createHash('sha256').update(m[1]!).digest('base64')}'`))];
  const styleHashes = [...new Set([...html.matchAll(inlineStyle)].map((m) => `'sha256-${createHash('sha256').update(m[1]!).digest('base64')}'`))];
  return [
    "default-src 'self'",
    `script-src 'self' ${hashes.join(' ')}`.trim(),
    `style-src 'self' ${styleHashes.join(' ')}`.trim(),
    "style-src-attr 'unsafe-inline'",
    "img-src 'self' data:",
    "font-src 'self'",
    "connect-src 'self'",
    "object-src 'none'",
    "base-uri 'self'",
    "form-action 'self'",
    "frame-ancestors 'none'",
  ].join('; ');
}
