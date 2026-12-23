import { afterAll, beforeAll, describe, expect, it } from 'bun:test';
import { mkdirSync, mkdtempSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { dirname, join } from 'node:path';
import { committedDates, lastModified } from './lastmod';

const [source, recorded] = Object.entries(committedDates())[0];
const box = mkdtempSync(join(tmpdir(), 'lastmod-'));
const full = join(box, 'full');
const shallow = join(box, 'shallow');

function git(...args: string[]): void {
  const identity = ['-c', 'user.name=test', '-c', 'user.email=test@example.invalid', '-c', 'commit.gpgsign=false'];
  const run = Bun.spawnSync(['git', ...identity, ...args], { cwd: box, stderr: 'pipe' });
  if (run.exitCode !== 0) throw new Error(run.stderr.toString());
}

function commit(path: string, date: string): void {
  mkdirSync(dirname(join(full, path)), { recursive: true });
  writeFileSync(join(full, path), date);
  git('-C', full, 'add', '--all');
  git('-C', full, 'commit', '--quiet', '--no-verify', `--date=${date}T12:00:00`, `--message=${date}`);
}

describe.skipIf(!Bun.which('git'))('lastModified', () => {
  beforeAll(() => {
    git('init', '--quiet', full);
    commit(source, '2001-02-03');
    commit('other.md', '2004-05-06');
    git('clone', '--quiet', '--depth=1', `file://${full}`, shallow);
  });
  afterAll(() => rmSync(box, { recursive: true, force: true }));

  it('takes the date of the last commit that touched the source', () => {
    expect(lastModified(full, source)).toBe('2001-02-03');
  });

  it('takes the recorded date in a shallow clone, where git gives every source the date of its one commit', () => {
    expect(lastModified(shallow, source)).toBe(recorded);
  });
});
