import { copyFileSync, mkdirSync, readdirSync, readFileSync, writeFileSync } from 'node:fs';
import { join } from 'node:path';

const ink = '#0e1116';
const iconViolet = '#8b5cf6';

/** Generates the favicon family and puts the share cards of the sections beside it. */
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

  const cards = join(site, '../assets/brand/cards');
  const pictures = readdirSync(cards);
  for (const picture of pictures) copyFileSync(join(cards, picture), join(out, picture));
  copyFileSync(join(out, 'og-home.png'), join(out, 'og.png'));
  console.log(`brand: SVG, ICO, 5 PNG sizes, apple-touch icon and ${pictures.length} Open Graph images`);
}
