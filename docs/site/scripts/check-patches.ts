import { existsSync, readdirSync, readFileSync } from "node:fs";
import { join } from "node:path";

type Patches = { patchedDependencies?: Record<string, string> };

const root = join(import.meta.dir, "..");
const pkg = JSON.parse(readFileSync(join(root, "package.json"), "utf8")) as Patches & { dependencies: Record<string, string>; devDependencies: Record<string, string> };
const lock = Bun.JSONC.parse(readFileSync(join(root, "bun.lock"), "utf8")) as Patches & { packages: Record<string, [string]> };
const declared = pkg.patchedDependencies ?? {};
const locked = lock.patchedDependencies ?? {};
const problems: string[] = [];

const router = "@react-router/dev";
const mdx = "fumadocs-mdx";
for (const name of [router, mdx]) {
  const version = lock.packages[name]?.[0];
  if (!version || !declared[version]) problems.push(`Missing patch for ${version ?? name}`);
}

for (const [key, file] of Object.entries(declared)) {
  const name = key.slice(0, key.lastIndexOf("@"));
  const resolved = lock.packages[name]?.[0];
  const pin = pkg.dependencies[name] ?? pkg.devDependencies[name];
  if (!pin || `${name}@${pin}` !== resolved) problems.push(`${name}: package.json must pin the exact bun.lock resolution ${resolved ?? "(missing)"}`);
  if (resolved !== key) problems.push(`${key}: bun.lock resolves ${resolved ?? "nothing"}; rebuild with 'bun patch ${name}@<version>'`);
  if (locked[key] !== file) problems.push(`${key}: bun.lock does not record this patch; run 'bun install'`);
  if (file !== `patches/${key.replaceAll("/", "%2F")}.patch`) problems.push(`${key}: wrong patch file name ${file}`);
  if (!existsSync(join(root, file))) problems.push(`${key}: patch file ${file} does not exist`);
}
for (const key of Object.keys(locked)) if (!(key in declared)) problems.push(`${key}: bun.lock records a patch package.json does not declare`);

const dir = join(root, "patches");
if (existsSync(dir)) {
  for (const file of readdirSync(dir)) {
    if (!Object.values(declared).includes(`patches/${file}`)) problems.push(`patches/${file}: no patchedDependencies entry names it`);
  }
}

if (!process.argv.includes("--static")) {
  const vite = join(root, "node_modules", router, "dist/vite.js");
  if (!existsSync(vite)) problems.push(`Missing ${router}/dist/vite.js; run 'bun install'`);
  else if (!/\bretryCount = 2\b[^}\n]*\btimeout = 6e4\b/.test(readFileSync(vite, "utf8"))) {
    problems.push(`${router}/dist/vite.js: expected retryCount = 2 and timeout = 6e4 in prerender defaults`);
  }
  const macro = join(root, "node_modules", mdx, "dist/runtime/macro.js");
  if (!existsSync(macro)) problems.push(`Missing ${mdx}/dist/runtime/macro.js; run 'bun install'`);
  else if (!readFileSync(macro, "utf8").includes("void Object.assign(promise")) {
    problems.push(`${mdx}/dist/runtime/macro.js: expected void Object.assign(promise in the rejection handler`);
  }
}

for (const problem of problems) console.error(problem);
console.log(`${Object.keys(declared).length} patched dependencies checked, ${problems.length} problems`);
process.exit(problems.length ? 1 : 0);
