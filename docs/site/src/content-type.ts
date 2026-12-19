const types: Record<string, string> = {
  '.html': 'text/html; charset=utf-8',
  '.md': 'text/markdown; charset=utf-8',
  '.txt': 'text/plain; charset=utf-8',
  '.xml': 'application/xml; charset=utf-8',
  '.json': 'application/json; charset=utf-8',
  '.webmanifest': 'application/manifest+json; charset=utf-8',
  '.svg': 'image/svg+xml',
  '.ico': 'image/x-icon',
  '.png': 'image/png',
  '.sh': 'text/plain; charset=utf-8',
};

const exact: Record<string, string> = {
  '/blog/rss.xml': 'application/rss+xml; charset=utf-8',
  '/blog/feed.xml': 'application/atom+xml; charset=utf-8',
  '/sitemap.xml': 'application/xml; charset=utf-8',
};

/** The content type of a file by extension, or undefined to let the runtime decide. */
export function contentType(path: string): string | undefined {
  const known = Object.entries(exact).find(([suffix]) => path.endsWith(suffix));
  if (known) return known[1];
  const dot = path.lastIndexOf('.');
  return dot < 0 ? undefined : types[path.slice(dot)];
}
