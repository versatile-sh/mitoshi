import { Glob } from 'bun';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import { languages, pathIn, plainPath } from '../src/languages';
import { tradeWords } from '../src/plain-words';
import { languagesOf } from '../src/translations';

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
  /sem (nenhum )?(custo|peso) (extra|adicional)/i,
  /\bgarant(e|em|ia|ido|imos)\b/i,
  /instant[âa]ne/i,
  /economiz(a|e) \d+\s?%/i,
  /todos os eventos/i,
  /\bcertificad[oa]\b/i,
  /à prova de/i,
  /nenhum dado sai/i,
  /um clique/i,
  /mais r[áa]pid[oa] do/i,
  /\bl[íi]der\b/i,
  /confiado por|usado por \d/i,
  /[úu]nic[oa] (ferramenta|solu[çc][ãa]o|plataforma|forma)/i,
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

const problems: string[] = [];
for (const { prefix } of languages) {
  const page = readFileSync(join(root, prefix, 'index.html'), 'utf8');
  const said = [text(page), ...[...page.matchAll(/\s(?:alt|title|aria-label|aria-valuetext|content)="([^"]*)"/g)].map((m) => m[1]!)];
  for (const hit of hits(page)) problems.push(`held claim on the landing page ${prefix || '/'}: ${hit}`);
  for (const word of new Set(said.flatMap(tradeWords))) problems.push(`the landing page ${prefix || '/'} says "${word}", a word that only an expert knows (src/plain-words.ts)`);
}
for (const problem of problems) console.error(problem);

let warned = 0;
for (const language of languages) {
  for (const file of new Glob(`${pathIn(language, '/docs').slice(1)}/**/index.html`).scanSync(root)) {
    if (!languagesOf(plainPath(`/${file.replace(/\/index\.html$/, '')}`)).includes(language)) continue;
    for (const hit of hits(readFileSync(join(root, file), 'utf8'))) {
      console.warn(`warning: ${file} repeats a held claim of the repository docs: ${hit}`);
      warned++;
    }
  }
}

console.log(`claims: ${problems.length} held claims and trade words on ${languages.length} landing pages, ${warned} warnings in docs`);
process.exit(problems.length ? 1 : 0);
