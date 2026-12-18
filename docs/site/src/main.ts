import { join, normalize } from 'node:path';
import { contentType } from './content-type';

const root = join(import.meta.dir, '../build/client');
const security = {
  'x-content-type-options': 'nosniff',
  'referrer-policy': 'strict-origin-when-cross-origin',
  'x-frame-options': 'DENY',
};

async function file(path: string, status = 200): Promise<Response | null> {
  const full = normalize(join(root, path));
  if (!full.startsWith(`${root}/`)) return null;
  const f = Bun.file(full);
  if (!(await f.exists())) return null;
  const cache = path.startsWith('/assets/') ? 'public, max-age=31536000, immutable' : 'public, max-age=0, must-revalidate';
  const type = contentType(full) ?? (path === '/api/search' ? 'application/json; charset=utf-8' : path === '/install' ? 'text/plain; charset=utf-8' : f.type);
  return new Response(f, { status, headers: { ...security, 'cache-control': cache, 'content-type': type } });
}

/** Serves the built site: files, directory indexes, the installer at /install and the not-found page with a 404. */
export async function handle(req: Request): Promise<Response> {
  const url = new URL(req.url);
  const path = decodeURIComponent(url.pathname);
  if (path === '/up') return new Response('ok');
  if (req.method !== 'GET' && req.method !== 'HEAD') return new Response('Method not allowed', { status: 405 });
  if (path.length > 1 && path.endsWith('/')) return Response.redirect(new URL(path.replace(/\/+$/, ''), req.url).href, 301);
  const found = await file(path);
  if (found) return found;
  if (path.startsWith('/assets/')) {
    return new Response('Not found', { status: 404, headers: { ...security, 'content-type': 'text/plain; charset=utf-8', 'cache-control': 'no-store' } });
  }
  return (await file(`${path}/index.html`)) ?? (await file('/__spa-fallback.html', 404)) ?? new Response('Not found', { status: 404 });
}

if (import.meta.main) {
  const server = Bun.serve({ port: Number(process.env.PORT || 3000), fetch: handle });
  console.log(`Mitoshi site on :${server.port}`);
}
