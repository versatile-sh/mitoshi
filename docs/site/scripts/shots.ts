import { mkdirSync, mkdtempSync, readdirSync, rmSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { parseArgs } from 'node:util';
import { shotFiles, shotPath, webpWidth, type ShotId } from '../app/lib/shot-files';

const { values, positionals } = parseArgs({ args: Bun.argv.slice(2), options: { from: { type: 'string' } }, allowPositionals: true });
const known = Object.keys(shotFiles) as ShotId[];
const unknown = positionals.filter((name) => !known.some((id) => id === name));
if (unknown.length) {
  console.error(`no picture called ${unknown.join(', ')}. usage: bun run shots [--from <address of a running Mitoshi>] [${known.join('|')}]`);
  process.exit(2);
}
const ids = positionals.length ? known.filter((id) => positionals.some((name) => id === name || id === `${name}-phone`)) : known;
const themes = ['dark', 'light'] as const;

const web = join(import.meta.dir, '../../../web');
const out = join(import.meta.dir, '../public/shots');
const scratch = mkdtempSync(join(tmpdir(), 'mitoshi-shots-'));

function run(command: string[], options: { cwd?: string; env?: Record<string, string | undefined>; loud?: boolean } = {}) {
  const result = Bun.spawnSync(command, { cwd: options.cwd, env: { ...process.env, ...options.env }, stdout: options.loud ? 'inherit' : 'ignore', stderr: options.loud ? 'inherit' : 'pipe' });
  if (result.exitCode === 0) return;
  console.error(`${command.join(' ')}\n${result.stderr?.toString() ?? ''}`);
  process.exit(1);
}

run(['pnpm', 'captures', '--grep', `(${themes.join('|')}) (${ids.join('|')})$`], { cwd: web, env: { CAPTURES: scratch, ...(values.from ? { CAPTURES_FROM: values.from } : {}) }, loud: true });

mkdirSync(out, { recursive: true });
const taken = new Set(ids.flatMap((id) => themes.map((theme) => `${id}-${theme}`)));
for (const file of readdirSync(out)) {
  const name = file.replace(/-\d+\.\w+$/, '');
  if (taken.has(name) || !known.some((id) => themes.some((theme) => name === `${id}-${theme}`))) rmSync(join(out, file));
}

for (const id of ids) {
  for (const theme of themes) {
    const capture = join(scratch, `${id}-${theme}.png`);
    for (const width of shotFiles[id].widths) {
      const png = join(scratch, `${id}-${theme}-${width}.png`);
      run(['magick', capture, '-resize', `${width}x`, '-strip', png]);
      run(['avifenc', '-q', '60', '-s', '4', '-j', '2', '--yuv', '444', png, join(out, '..', shotPath(id, theme, width, 'avif'))]);
      if (width === webpWidth(id)) run(['magick', png, '-quality', '78', '-define', 'webp:method=6', join(out, '..', shotPath(id, theme, width, 'webp'))]);
    }
  }
}

rmSync(scratch, { recursive: true, force: true });
console.log(`shots: ${ids.length} pictures in both themes written to public/shots`);
