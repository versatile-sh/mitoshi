import { Glob } from 'bun';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';

const root = join(import.meta.dir, '../build/client');

const held = [
  /zero[- ]overhead/i,
  /tiny footprint/i,
  /under 1\s?%/i,
  /less than 1\s?%/i,
  /makes? ci faster/i,
  /save \d+\s?%/i,
  /instant(ly)?\b/i,
  /guarantee[sd]? (delivery|every|savings|deletion|that)/i,
  /every event/i,
  /1\s?% of one core/i,
  /under \d+\s?MB/i,
  /never fails the job/i,
  /exact bill/i,
  /free to operate/i,
  /always finds/i,
  /fixes flaky/i,
  /one command installs everything/i,
  /one[- ]click/i,
  /works in every workflow/i,
  /no data (ever )?leaves/i,
  /air[- ]gapped/i,
  /tamper[- ]proof/i,
  /certified/i,
  /safe autonomous/i,
  /logs never/i,
  /\bfastest\b/i,
  /trusted by/i,
  /\bthe only (tool|way|platform|solution|option)\b/i,
  /identical permissions/i,
];

const text = (html: string) =>
  html
    .replace(/<script[\s\S]*?<\/script>/g, ' ')
    .replace(/<style[\s\S]*?<\/style>/g, ' ')
    .replace(/<[^>]+>/g, ' ')
    .replace(/&#x27;|&#39;/g, String.fromCharCode(39))
    .replace(/&amp;/g, '&')
    .replace(/\s+/g, ' ');

function hits(html: string): string[] {
  const flat = text(html);
  return held.flatMap((pattern) => [...flat.matchAll(new RegExp(pattern.source, `${pattern.flags}g`))].map((m) => `${pattern} in "${flat.slice(Math.max(0, m.index! - 40), m.index! + 60)}"`));
}

const home = hits(readFileSync(join(root, 'index.html'), 'utf8'));
for (const hit of home) console.error(`held claim on the landing page: ${hit}`);

let warned = 0;
for (const file of new Glob('docs/**/index.html').scanSync(root)) {
  for (const hit of hits(readFileSync(join(root, file), 'utf8'))) {
    console.warn(`warning: ${file} repeats a held claim of the repository docs: ${hit}`);
    warned++;
  }
}

console.log(`claims: ${home.length} held on the landing page, ${warned} warnings in docs`);
process.exit(home.length ? 1 : 0);
