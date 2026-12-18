import { Glob } from "bun";
import { readFileSync } from "node:fs";
import { join } from "node:path";

const root = join(import.meta.dir, "../build/client/assets");
const nodeOnly = /(?<![\w$.])process\.[A-Za-z]/g;
const found: string[] = [];

for (const file of new Glob("**/*.js").scanSync(root)) {
  const code = readFileSync(join(root, file), "utf8");
  for (const m of code.matchAll(nodeOnly)) {
    if (/typeof process\b/.test(code.slice(Math.max(0, m.index! - 120), m.index!))) continue;
    found.push(`${file}: ${code.slice(Math.max(0, m.index! - 60), m.index! + 40).replace(/\s+/g, " ")}`);
  }
}

for (const f of found) console.error(`node-only global in the browser bundle: ${f}`);
console.log(`client bundle: ${found.length} reference(s) to process`);
process.exit(found.length ? 1 : 0);
