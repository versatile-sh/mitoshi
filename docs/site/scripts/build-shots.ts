import { existsSync, mkdirSync, mkdtempSync, rmSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { shotFiles, shotPath, webpWidth, type ShotId } from '../app/lib/shot-files';

const source = process.argv[2];
if (!source) {
  console.error('usage: bun scripts/build-shots.ts <folder of captures>');
  process.exit(2);
}

const ids = Object.keys(shotFiles) as ShotId[];
const themes = ['dark', 'light'] as const;
const missing = ids.flatMap((id) => themes.map((theme) => `${id}-${theme}.png`)).filter((file) => !existsSync(join(source, file)));
if (missing.length) throw new Error(`no capture called ${missing.join(', ')} in ${source}`);

const out = join(import.meta.dir, '../public');
const scratch = mkdtempSync(join(tmpdir(), 'mitoshi-shots-'));
rmSync(join(out, 'shots'), { recursive: true, force: true });
mkdirSync(join(out, 'shots'), { recursive: true });

function run(command: string[]) {
  const result = Bun.spawnSync(command, { stdout: 'ignore', stderr: 'pipe' });
  if (result.exitCode !== 0) {
    console.error(`${command.join(' ')}\n${result.stderr.toString()}`);
    process.exit(1);
  }
}

for (const id of ids) {
  for (const theme of themes) {
    for (const width of shotFiles[id].widths) {
      const png = join(scratch, `${id}-${theme}-${width}.png`);
      run(['magick', join(source, `${id}-${theme}.png`), '-resize', `${width}x`, '-strip', png]);
      run(['avifenc', '-q', '60', '-s', '4', '-j', '2', '--yuv', '444', png, join(out, shotPath(id, theme, width, 'avif'))]);
      if (width === webpWidth(id)) run(['magick', png, '-quality', '78', '-define', 'webp:method=6', join(out, shotPath(id, theme, width, 'webp'))]);
    }
  }
}

rmSync(scratch, { recursive: true, force: true });
console.log(`shots: ${ids.length} pictures in both themes written to public/shots`);
