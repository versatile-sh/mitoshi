import { join, normalize } from 'node:path';
import { contentType } from './content-type';
import { csp, immutableCache, revalidateCache, securityHeaders } from './headers';
import { groupRedirects } from './nav';

const root = join(import.meta.dir, '../build/client');
const policies = new Map<string, string>();

async function file(path: string, status = 200): Promise<Response | null> {
  const full = normalize(join(root, path));
  if (!full.startsWith(`${root}/`)) return null;
  const f = Bun.file(full);
  if (!(await f.exists())) return null;
  const type = contentType(full) ?? (path === '/api/search' ? 'application/json; charset=utf-8' : path === '/install' ? 'text/plain; charset=utf-8' : f.type);
  const headers: Record<string, string> = { ...securityHeaders, 'cache-control': path.startsWith('/assets/') ? immutableCache : revalidateCache, 'content-type': type };
  if (!type.startsWith('text/html')) return new Response(f, { status, headers });
  const key = `${full}:${f.lastModified}`;
  let policy = policies.get(key);
  if (!policy) {
    policy = csp(await f.text());
    policies.set(key, policy);
  }
  return new Response(f, { status, headers: { ...headers, 'content-security-policy': policy } });
}

/** Serves the built site: files, directory indexes, the installer at /install and the not-found page with a 404. */
export async function handle(req: Request): Promise<Response> {
  const url = new URL(req.url);
  const path = decodeURIComponent(url.pathname);
  if (path === '/up') return new Response('ok');
  if (req.method !== 'GET' && req.method !== 'HEAD') return new Response('Method not allowed', { status: 405 });
  if (path.length > 1 && path.endsWith('/')) return Response.redirect(new URL(path.replace(/\/+$/, ''), req.url).href, 301);
  const folder = groupRedirects[path];
  if (folder) return Response.redirect(new URL(folder, req.url).href, 302);
  const found = await file(path);
  if (found) return found;
  if (path.startsWith('/assets/')) {
    return new Response('Not found', { status: 404, headers: { ...securityHeaders, 'content-type': 'text/plain; charset=utf-8', 'cache-control': 'no-store' } });
  }
  return (await file(`${path}/index.html`)) ?? (await file('/__spa-fallback.html', 404)) ?? new Response('Not found', { status: 404 });
}

if (import.meta.main) {
  const server = Bun.serve({ port: Number(process.env.PORT || 3000), fetch: handle });
  console.log(`Mitoshi site on :${server.port}`);
}
