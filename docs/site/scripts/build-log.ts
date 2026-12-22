import { join } from 'node:path';

const [source] = process.argv.slice(2);
if (!source) throw new Error('usage: bun scripts/build-log.ts <log file>');

const wide = 112;
const lines = (await Bun.file(source).text()).trimEnd().split('\n').map((text) => text.replaceAll('\t', '    '));
const pixels = new Uint8Array(wide * lines.length);
lines.forEach((text, y) => {
  for (let x = 0; x < Math.min(text.length, wide); x++) if (text[x] !== ' ') pixels[y * wide + x] = 255;
});
const header = new TextEncoder().encode(`P5\n${wide} ${lines.length}\n255\n`);
const out = join(import.meta.dir, '../public/media/log.webp');
const picture = Bun.spawn(['magick', 'pgm:-', '-background', 'black', '-alpha', 'copy', '-define', 'webp:lossless=true', out], { stdin: new Blob([header, pixels]) });
if ((await picture.exited) !== 0) throw new Error('the picture of the log could not be written');
console.log(`${lines.length} lines -> ${out}`);
