import { afterAll, beforeAll, describe, expect, it } from 'bun:test';
import { mkdirSync, mkdtempSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { dirname, join } from 'node:path';
import { committedDates, lastModified, newerOriginal } from './lastmod';

const [source, recorded] = Object.entries(committedDates())[0];
const box = mkdtempSync(join(tmpdir(), 'lastmod-'));
const full = join(box, 'full');
const shallow = join(box, 'shallow');

function git(...args: string[]): void {
  const identity = ['-c', 'user.name=test', '-c', 'user.email=test@example.invalid', '-c', 'commit.gpgsign=false'];
  const run = Bun.spawnSync(['git', ...identity, ...args], { cwd: box, stderr: 'pipe' });
  if (run.exitCode !== 0) throw new Error(run.stderr.toString());
}

function commit(path: string, date: string, text = date): void {
  mkdirSync(dirname(join(full, path)), { recursive: true });
  writeFileSync(join(full, path), text);
  git('-C', full, 'add', '--all');
  git('-C', full, 'commit', '--quiet', '--no-verify', `--date=${date}T12:00:00`, `--message=${date}`);
}

const menu = (words: string) => `{ slug: 'faq', description: 'old' },\n{ slug: 'sampler', description: '${words}' },\n`;

describe.skipIf(!Bun.which('git'))('lastModified', () => {
  beforeAll(() => {
    git('init', '--quiet', full);
    commit(source, '2001-02-03');
    commit('other.md', '2004-05-06');
    commit('nav.ts', '2007-08-09', menu('old'));
    commit('nav.ts', '2010-11-12', menu('new'));
    git('clone', '--quiet', '--depth=1', `file://${full}`, shallow);
  });
  afterAll(() => rmSync(box, { recursive: true, force: true }));

  it('takes the date of the last commit that touched the source', () => {
    expect(lastModified(full, source)).toBe('2001-02-03');
  });

  it('takes the date of one line of the menu, not the one of its file', () => {
    expect(lastModified(full, 'nav.ts#faq')).toBe('2007-08-09');
    expect(lastModified(full, 'nav.ts#sampler')).toBe('2010-11-12');
  });

  it('takes today for a line that is not committed yet', () => {
    writeFileSync(join(full, 'nav.ts'), menu('newer'));
    expect(lastModified(full, 'nav.ts#faq')).toBe('2007-08-09');
    expect(lastModified(full, 'nav.ts#sampler')).toBe(new Date().toLocaleDateString('sv-SE'));
  });

  it('takes the recorded date in a shallow clone, where git gives every source the date of its one commit', () => {
    expect(lastModified(shallow, source)).toBe(recorded);
  });
});

describe('newerOriginal', () => {
  const guide = 'docs/pt-br/guide/01-start.md';
  const later = (dates: Record<string, string>) => newerOriginal((path) => dates[path], guide);

  it('gives the day on which the English page changed after its translation', () => {
    expect(later({ 'docs/guide/01-start.md': '2026-12-24', [guide]: '2026-12-23' })).toBe('2026-12-24');
  });

  it('gives nothing when both changed on the same day', () => {
    expect(later({ 'docs/guide/01-start.md': '2026-12-23', [guide]: '2026-12-23' })).toBeUndefined();
  });

  it('gives nothing when the translation is the newer one', () => {
    expect(later({ 'docs/guide/01-start.md': '2026-12-23', [guide]: '2026-12-24' })).toBeUndefined();
  });

  it('gives nothing when a date is not known', () => {
    expect(later({ [guide]: '2026-12-23' })).toBeUndefined();
  });

  it('gives nothing for the English page itself', () => {
    expect(newerOriginal(() => '2026-12-23', 'docs/guide/01-start.md')).toBeUndefined();
  });
});
