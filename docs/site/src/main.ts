import { join, normalize } from 'node:path';
import { brotliCompressSync, gzipSync } from 'node:zlib';
import { contentType } from './content-type';
import { csp, edgeCache, immutableCache, revalidateCache, securityHeaders } from './headers';
import { languageOf, pathIn, plainPath } from './languages';
import { languageOf, missingIn } from './languages';
import { groupRedirects } from './nav';

const root = join(import.meta.dir, '../build/client');
const policies = new Map<string, string>();
const compressed = new Map<string, Blob>();
const compressible = /^(text\/|application\/(json|xml|manifest\+json)|image\/svg\+xml)/;

type Encoding = 'br' | 'gzip';

function negotiate(accept: string | null): Encoding | null {
  if (!accept) return null;
  if (/\bbr\b/.test(accept)) return 'br';
  if (/\bgzip\b/.test(accept)) return 'gzip';
  return null;
}

async function encode(f: Bun.BunFile, key: string, encoding: Encoding): Promise<Blob> {
  const id = `${encoding}:${key}`;
  let body = compressed.get(id);
  if (!body) {
    const raw = new Uint8Array(await f.arrayBuffer());
    body = new Blob([encoding === 'br' ? brotliCompressSync(raw) : gzipSync(raw, { level: 9 })]);
    compressed.set(id, body);
  }
  return body;
}

async function file(path: string, status = 200, accept: string | null = null): Promise<Response | null> {
  const full = normalize(join(root, path));
  if (!full.startsWith(`${root}/`)) return null;
  const f = Bun.file(full);
  if (!(await f.exists())) return null;
  const type = contentType(full) ?? (path.startsWith('/api/search') ? 'application/json; charset=utf-8' : path === '/install' ? 'text/plain; charset=utf-8' : f.type);
  const headers: Record<string, string> = { ...securityHeaders, 'cache-control': path.startsWith('/assets/') ? immutableCache : revalidateCache, 'content-type': type };
  const edge = edgeCache(path, status);
  if (edge) headers['cloudflare-cdn-cache-control'] = edge;
  const encoding = compressible.test(type) ? negotiate(accept) : null;
  const key = `${full}:${f.lastModified}`;
  if (encoding) headers['vary'] = 'accept-encoding';
  if (!type.startsWith('text/html')) {
    if (!encoding) return new Response(f, { status, headers });
    return new Response(await encode(f, key, encoding), { status, headers: { ...headers, 'content-encoding': encoding } });
  }
  let policy = policies.get(key);
  if (!policy) {
    policy = csp(await f.text());
    policies.set(key, policy);
  }
  const withPolicy = { ...headers, 'content-security-policy': policy };
  if (!encoding) return new Response(f, { status, headers: withPolicy });
  return new Response(await encode(f, key, encoding), { status, headers: { ...withPolicy, 'content-encoding': encoding } });
}

/** Serves the built site: files, directory indexes, the installer at /install and, with a 404, the missing page of the language. */
export async function handle(req: Request): Promise<Response> {
  const url = new URL(req.url);
  const path = decodeURIComponent(url.pathname);
  if (path === '/up') return new Response('ok');
  if (req.method !== 'GET' && req.method !== 'HEAD') return new Response('Method not allowed', { status: 405 });
  if (path.length > 1 && path.endsWith('/')) return Response.redirect(new URL(path.replace(/\/+$/, ''), req.url).href, 301);
  const folder = groupRedirects[plainPath(path)];
  if (folder) return Response.redirect(new URL(pathIn(languageOf(path), folder), req.url).href, 302);
  const accept = req.headers.get('accept-encoding');
  const found = await file(path, 200, accept);
  if (found) return found;
  if (path.startsWith('/assets/')) {
    return new Response('Not found', { status: 404, headers: { ...securityHeaders, 'content-type': 'text/plain; charset=utf-8', 'cache-control': 'no-store' } });
  }
  return (await file(`${path}/index.html`, 200, accept)) ?? (await file(`${missingIn(languageOf(path))}.html`, 404, accept)) ?? new Response('Not found', { status: 404 });
}

if (import.meta.main) {
  const server = Bun.serve({ port: Number(process.env.PORT || 3000), fetch: handle });
  console.log(`Mitoshi site on :${server.port}`);
}
