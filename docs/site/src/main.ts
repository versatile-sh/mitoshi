import { join } from 'node:path';
import { contentType } from './content-type';
import { groupRedirects } from './docs-urls';
import { createFiles, read, type Served } from './files';
import { twinHeaders } from './find';
import { csp, edgeCache, immutableCache, revalidateCache, securityHeaders } from './headers';
import { languageOf, missingFor, pathIn, plainPath } from './languages';
import { siteUrl } from './site';

const twin = twinHeaders(siteUrl);

async function own({ path, status, file, name }: Served): Promise<Record<string, string>> {
  const headers: Record<string, string> = { ...securityHeaders, ...twin({ path, status }) };
  if (!file || !name) return headers;
  const type = contentType(name) ?? (path.startsWith('/api/search') ? 'application/json; charset=utf-8' : path === '/install' ? 'text/plain; charset=utf-8' : file.type);
  headers['content-type'] = type;
  headers['cache-control'] = path.startsWith('/assets/') ? immutableCache : revalidateCache;
  const edge = edgeCache(path, status);
  if (edge) headers['cloudflare-cdn-cache-control'] = edge;
  if (type.startsWith('text/html')) headers['content-security-policy'] = csp(await file.text());
  return headers;
}

const answer = createFiles(join(import.meta.dir, '../build/client'), { missing: (path) => `${missingFor(path)}.html`, headers: own });

/** Serves the built site: files, directory indexes, the installer at /install and, with a 404, the missing page of that part and language. */
export async function handle(req: Request): Promise<Response> {
  const asked = read(req);
  if (asked instanceof Response) return asked;
  const folder = groupRedirects[plainPath(asked.path)];
  if (folder) return Response.redirect(new URL(pathIn(languageOf(asked.path), folder), req.url).href, 302);
  return answer(req, asked.path);
}

if (import.meta.main) {
  const server = Bun.serve({ port: Number(process.env.PORT || 3000), fetch: handle });
  console.log(`Mitoshi site on :${server.port}`);
}
