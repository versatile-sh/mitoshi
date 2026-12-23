import { copyFileSync, mkdirSync, readFileSync, writeFileSync } from 'node:fs';
import { join } from 'node:path';
import { messages } from '../app/messages';
import { languages, suffixOf } from '../src/languages';
import { siteUrl } from '../src/site';
import { socialCard, type CardText } from './social-card';

const ink = '#0e1116';
const iconViolet = '#8b5cf6';

/** Generates the favicon family and section social cards with the site's bundled fonts. */
export function generateBrandAssets(site: string) {
  const command = Bun.which('magick') ?? Bun.which('convert');
  if (!command) throw new Error('Brand assets require ImageMagick (magick or convert). Install imagemagick before running generate, dev or build.');
  const out = join(site, 'public');
  const mark = readFileSync(join(site, '../assets/brand/mark.svg'), 'utf8');
  const bars = /<path\b[^>]*\bd="([^"]+)"/.exec(mark)?.[1];
  if (!bars) throw new Error('Brand mark has no path: docs/assets/brand/mark.svg');
  mkdirSync(out, { recursive: true });
  const rsvg = Bun.which('rsvg-convert');
  const raster = (svg: string) => {
    if (!rsvg) return null;
    const result = Bun.spawnSync([rsvg, '--format', 'png'], { stdin: Buffer.from(svg), stdout: 'pipe', stderr: 'pipe' });
    if (result.exitCode !== 0) throw new Error(`Brand asset rendering failed: ${result.stderr.toString()}`);
    return result.stdout;
  };
  const run = (args: string[], svg?: string) => {
    const png = svg ? raster(svg) : null;
    const input = png ? args.map((arg) => (arg === 'svg:-' ? 'png:-' : arg)) : args;
    const result = Bun.spawnSync([command, ...input], { stdin: png ?? (svg ? Buffer.from(svg) : undefined), stdout: 'pipe', stderr: 'pipe' });
    if (result.exitCode !== 0) throw new Error(`Brand asset generation failed: ${result.stderr.toString()}`);
    return result.stdout.toString();
  };
  const icon = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 16 16" width="512" height="512"><rect width="16" height="16" rx="3" fill="${ink}"/><g transform="translate(2.5 2.5) scale(.6875)"><path fill="${iconViolet}" d="${bars}"/></g></svg>`;
  writeFileSync(join(out, 'favicon.svg'), icon);
  for (const size of [16, 32, 48, 192, 512]) {
    run(['-background', 'none', 'svg:-', '-resize', `${size}x${size}`, '-depth', '8', '-strip', join(out, `favicon-${size}.png`)], icon);
  }
  run(['-background', ink, 'svg:-', '-resize', '180x180', '-alpha', 'remove', '-depth', '8', '-strip', join(out, 'apple-touch-icon.png')], icon);
  run([join(out, 'favicon-16.png'), join(out, 'favicon-32.png'), join(out, 'favicon-48.png'), '-strip', join(out, 'favicon.ico')]);

  const fonts = {
    title: join(site, 'node_modules/@fontsource/space-grotesk/files/space-grotesk-latin-500-normal.woff'),
    body: join(site, 'node_modules/@fontsource/noto-sans/files/noto-sans-latin-400-normal.woff'),
  };
  const word = /<path\b[^>]*\bd="([^"]+)"/.exec(readFileSync(join(site, '../assets/brand/wordmark.svg'), 'utf8'))?.[1];
  if (!word) throw new Error('Wordmark has no path: docs/assets/brand/wordmark.svg');
  const cards = languages.flatMap((language) => {
    const said = messages[language.id];
    const { docs, blog } = said.cards;
    return [
      { name: `home${suffixOf(language)}`, said, corner: new URL(siteUrl).host, title: said.hero.title, description: said.meta.card },
      { name: `docs${suffixOf(language)}`, said, corner: docs.corner, title: docs.title, description: docs.text },
      { name: `blog${suffixOf(language)}`, said, corner: blog.corner, title: blog.title, description: blog.text },
    ];
  });
  const letters = ({ font, size }: CardText) => ['-font', fonts[font], '-kerning', font === 'title' ? String(size * -0.035) : '0', '-pointsize', String(size)];
  for (const { name, said, ...card } of cards) {
    const { ground, texts } = socialCard(site, { mark: bars, word }, card, said);
    const widths = run([...texts.flatMap((text) => [...letters(text), `label:${text.words}`]), '-format', '%w\n', 'info:']).trim().split('\n').map(Number);
    const wide = texts.find(({ room }, index) => !(widths[index]! <= room));
    if (wide) throw new Error(`The share card ${name} has ${wide.room} pixels for “${wide.words}”, which needs more. Write it shorter in app/messages.`);
    if (texts.some(({ font, size, y }) => font === 'title' && y - size * 0.72 < 100)) throw new Error(`The headline of the share card ${name} reaches the logo. Write it shorter in app/messages.`);
    const written = texts.flatMap((text) => [...letters(text), '-fill', text.fill, '-annotate', `+${text.x}+${text.y}`, text.words]);
    run(['svg:-', ...written, '-depth', '8', '-strip', join(out, `og-${name}.png`)], ground);
  }
  copyFileSync(join(out, 'og-home.png'), join(out, 'og.png'));
  console.log(`brand: SVG, ICO, 5 PNG sizes, apple-touch icon and ${cards.length} Open Graph images`);
}
