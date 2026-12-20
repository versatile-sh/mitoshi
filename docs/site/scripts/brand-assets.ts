import { copyFileSync, mkdirSync, readFileSync, writeFileSync } from 'node:fs';
import { join } from 'node:path';
import { meta, siteUrl } from '../src/site';

const paper = '#f5f5f2';
const ink = '#0e1116';
const violet = '#6234ce';
const mist = '#e9e4fe';
const iconViolet = '#8b5cf6';

function wrap(text: string, limit: number): string[] {
  return text.split(' ').reduce<string[]>((lines, word) => {
    const last = lines.at(-1);
    if (last && last.length + word.length + 1 <= limit) lines[lines.length - 1] = `${last} ${word}`;
    else lines.push(word);
    return lines;
  }, []);
}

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

  const displayFont = join(site, 'node_modules/@fontsource/space-grotesk/files/space-grotesk-latin-700-normal.woff');
  const bodyFont = join(site, 'node_modules/@fontsource/noto-sans/files/noto-sans-latin-400-normal.woff');
  const cards = [
    { name: 'home', label: 'GitHub Actions observability', title: meta.ogTitle, description: meta.ogDescription },
    { name: 'docs', label: 'Documentation', title: 'What do you want to see first?', description: 'Pick a starting point and follow it to a result you can check on your own runs.' },
    { name: 'blog', label: 'Blog', title: 'Notes from the Mitoshi team', description: 'CI observability, governance and audit, and using Mitoshi from a coding agent.' },
  ];
  const background = `<svg xmlns="http://www.w3.org/2000/svg" width="1200" height="630" viewBox="0 0 1200 630"><rect width="1200" height="630" fill="${paper}"/><path d="M910 0H1200V630H1110Z" fill="${mist}"/><path d="M1090 0H1200V630H1170Z" fill="#baa1ff"/><rect x="72" y="558" width="1056" height="2" fill="${mist}"/><g transform="translate(74 67) scale(3.5)"><path fill="${violet}" d="${bars}"/></g></svg>`;
  for (const card of cards) {
    const args = ['svg:-', '-font', displayFont, '-fill', ink, '-pointsize', '64', '-annotate', '+153+120', 'mitoshi', '-font', bodyFont, '-fill', violet, '-pointsize', '21', '-annotate', '+76+205', card.label, '-font', displayFont, '-fill', ink, '-pointsize', '58'];
    for (const [index, line] of wrap(card.title, 30).entries()) args.push('-annotate', `+72+${288 + index * 68}`, line);
    args.push('-font', bodyFont, '-fill', '#525a6c', '-pointsize', '25');
    for (const [index, line] of wrap(card.description, 67).entries()) args.push('-annotate', `+76+${448 + index * 36}`, line);
    args.push('-fill', violet, '-pointsize', '18', '-annotate', '+76+597', new URL(siteUrl).host, '-depth', '8', '-strip', join(out, `og-${card.name}.png`));
    run(args, background);
  }
  copyFileSync(join(out, 'og-home.png'), join(out, 'og.png'));
  console.log('brand: SVG, ICO, 5 PNG sizes, apple-touch icon and 3 section Open Graph images');
}
