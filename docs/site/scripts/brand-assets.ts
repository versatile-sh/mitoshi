import { copyFileSync, mkdirSync, readFileSync, writeFileSync } from 'node:fs';
import { join } from 'node:path';
import { en } from '../app/messages/en';
import { ptBr } from '../app/messages/pt-br';
import { siteUrl } from '../src/site';
import { socialCard } from './social-card';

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
  const home = { corner: new URL(siteUrl).host };
  const cards = [
    { name: 'home', said: en, ...home, title: en.hero.title, description: en.meta.card },
    { name: 'home-pt-br', said: ptBr, ...home, title: ptBr.hero.title, description: ptBr.meta.card },
    { name: 'docs', said: en, corner: 'Documentation', title: 'What do you want to see first?', description: 'Pick a starting point and follow it to a result you can check on your own runs.' },
    { name: 'blog', said: en, corner: 'Blog', title: 'Notes from the Mitoshi team', description: 'CI observability, governance and audit, and using Mitoshi from a coding agent.' },
  ];
  for (const { name, said, ...card } of cards) {
    const { ground, texts } = socialCard(site, { mark: bars, word }, card, said);
    const written = texts.flatMap(({ font, size, fill, under = 'none', x, y, words }) => ['-font', fonts[font], '-undercolor', under, '-kerning', font === 'title' ? String(size * -0.035) : '0', '-fill', fill, '-pointsize', String(size), '-annotate', `+${x}+${y}`, words]);
    run(['svg:-', ...written, '-depth', '8', '-strip', join(out, `og-${name}.png`)], ground);
  }
  copyFileSync(join(out, 'og-home.png'), join(out, 'og.png'));
  console.log(`brand: SVG, ICO, 5 PNG sizes, apple-touch icon and ${cards.length} Open Graph images`);
}
