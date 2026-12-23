import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import { languages, pathIn } from '../src/languages';
import { handle } from '../src/main';

const flight = 10 * 1460;
const tested: string[] = JSON.parse(readFileSync(join(import.meta.dir, '../lighthouserc.json'), 'utf8')).ci.collect.url;
const measured = languages.flatMap((language) => tested.map((url) => new URL(pathIn(language, new URL(url).pathname), url).href));
const heavy: string[] = [];

for (const url of measured) {
  const page = await handle(new Request(url, { headers: { 'accept-encoding': 'br' } }));
  const head = [...page.headers].reduce((n, [name, value]) => n + name.length + value.length + 4, 100);
  const bytes = head + (await page.arrayBuffer()).byteLength;
  const path = new URL(url).pathname;
  console.log(`weight: ${path} ${bytes} of ${flight} bytes`);
  if (bytes > flight) heavy.push(path);
}

for (const path of heavy) console.error(`${path} does not fit in the first ${flight} bytes a server may send, so a phone waits one more round trip for it`);
process.exit(heavy.length ? 1 : 0);
