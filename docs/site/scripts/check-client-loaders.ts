import { Glob } from "bun";
import { readFileSync } from "node:fs";
import { join } from "node:path";

const routes = join(import.meta.dir, "../app/routes");
const found: string[] = [];

for (const file of new Glob("**/*.tsx").scanSync(routes)) {
  const code = readFileSync(join(routes, file), "utf8");
  const start = code.search(/export\s+(async\s+)?function\s+clientLoader\b/);
  if (start < 0) continue;
  const next = code.slice(start + 1).search(/\n(export\s|function\s|const\s)/);
  const body = next < 0 ? code.slice(start) : code.slice(start, start + 1 + next);
  if (/from\s+["']@\/lib\/source["']/.test(code) && !/\bserverLoader\(/.test(body)) {
    found.push(`${file}: clientLoader reads the docs source, which is empty in the browser; use serverLoader()`);
  }
}

for (const f of found) console.error(f);
console.log(`client loaders: ${found.length} reading the server-only docs source`);
process.exit(found.length ? 1 : 0);
