import { mkdirSync, mkdtempSync, rmSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { shotFiles, shotPath, shotWidths, webpWidths, type Format, type ShotId, type Theme } from '../app/lib/shot-files';

const source = process.argv[2];
if (!source) {
  console.error('usage: bun scripts/build-shots.ts <folder of portal captures>');
  process.exit(2);
}

const out = join(import.meta.dir, '../public');
const scratch = mkdtempSync(join(tmpdir(), 'mitoshi-shots-'));
mkdirSync(join(out, 'shots'), { recursive: true });

function run(command: string[]) {
  const result = Bun.spawnSync(command, { stdout: 'ignore', stderr: 'pipe' });
  if (result.exitCode !== 0) {
    console.error(`${command.join(' ')}\n${result.stderr.toString()}`);
    process.exit(1);
  }
}

function encode(id: ShotId, theme: Theme, width: number, format: Format) {
  const file = shotFiles[id];
  const capture = join(source!, `pages-${theme}-${file.source}.png`);
  const png = join(scratch, `${id}-${theme}-${width}.png`);
  const crop = file.crop ? ['-crop', `${file.crop.width}x${file.crop.height}+${file.crop.x}+${file.crop.y}`, '+repage'] : [];
  run(['magick', capture, ...crop, '-resize', `${width}x`, '-strip', png]);
  const target = join(out, shotPath(id, theme, width, format));
  if (format === 'avif') run(['avifenc', '-q', '60', '-s', '4', '-j', '2', '--yuv', '444', png, target]);
  else run(['magick', png, '-quality', '78', '-define', 'webp:method=6', target]);
}

for (const id of Object.keys(shotFiles) as ShotId[]) {
  for (const theme of ['dark', 'light'] as const) {
    for (const width of shotWidths(id)) encode(id, theme, width, 'avif');
    for (const width of webpWidths(id)) encode(id, theme, width, 'webp');
  }
}

rmSync(scratch, { recursive: true, force: true });
console.log(`shots: ${Object.keys(shotFiles).length} images in both themes written to public/shots`);
