import { Glob } from 'bun';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';

const root = join(import.meta.dir, '../build/client');
const pane = 89;
const together = 24;
const label = 14;
const problems: string[] = [];
let [tables, widest, names] = [0, 0, 0];

for (const file of new Glob('**/index.html').scanSync(root)) {
  const html = readFileSync(join(root, file), 'utf8');
  const start = html.search(/<div[^>]*class="prose/);
  if (start < 0) continue;
  const text = html.slice(start, html.indexOf('</article>', start)).replaceAll(/<pre[\s\S]*?<\/pre>/g, '');
  for (const [, letters, labels] of text.matchAll(/<table[^>]*style="--sum:(\d+)([^"]*)/g)) {
    tables++;
    widest = Math.max(widest, Number(letters));
    const long = labels!.replace(/&[a-z#\d]+;|--name-\d+/g, ' ').split(/[\s:;/-]+/).find((word) => word.length > label);
    if (long) problems.push(`${file}: a phone writes the name of a column beside each value, with ${label} letters for a word. ${long} is longer.`);
    if (Number(letters) > pane) problems.push(`${file}: a table needs ${letters} letters and the page has ${pane}. Give it fewer columns.`);
  }
  for (const [, inner] of text.matchAll(/<code>([\s\S]*?)<\/code>/g)) {
    names++;
    const code = inner!.replace(/<(?!wbr)[^>]*>/g, '').replace(/&[a-z#\d]+;/g, '?');
    if (Math.max(...code.split(/<wbr\s*\/?>/).map((piece) => piece.trim().length)) > together) problems.push(`${file}: ${code} never goes on in the next line`);
  }
}

for (const problem of problems) console.error(problem);
console.log(`${tables} tables, the widest needs ${widest} of ${pane} letters, ${names} names in code, ${problems.length} problems`);
process.exit(problems.length || !tables || !names ? 1 : 0);
