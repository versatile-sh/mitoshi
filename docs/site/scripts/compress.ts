import { globSync, readFileSync, statSync, writeFileSync } from 'node:fs';
import { extname, join } from 'node:path';
import { brotliCompressSync, constants, gzipSync } from 'node:zlib';

const out = join(import.meta.dir, '../build/client');
const binary = new Set(['.woff2', '.woff', '.png', '.jpg', '.jpeg', '.webp', '.avif', '.ico', '.gz', '.br']);
const minimum = 1024;

let count = 0;
for (const file of globSync('**/*', { cwd: out })) {
  const path = join(out, file);
  if (!statSync(path).isFile() || binary.has(extname(file))) continue;
  const data = readFileSync(path);
  if (data.length < minimum) continue;
  const br = brotliCompressSync(data, { params: { [constants.BROTLI_PARAM_QUALITY]: 11, [constants.BROTLI_PARAM_SIZE_HINT]: data.length } });
  if (br.length >= data.length) continue;
  writeFileSync(`${path}.br`, br);
  writeFileSync(`${path}.gz`, gzipSync(data, { level: 9 }));
  count++;
}
console.log(`compress: ${count} files with .br and .gz`);
