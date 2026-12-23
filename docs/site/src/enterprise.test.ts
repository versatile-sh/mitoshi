import { describe, expect, it } from 'bun:test';
import { existsSync, readFileSync } from 'node:fs';
import { join } from 'node:path';
import { keptDays, repositories } from './enterprise';

const root = join(import.meta.dir, '../../..');
const code = join(root, 'internal/server/retention/retention.go');
const kept = Object.entries(keptDays);

describe('the numbers of the Enterprise section', () => {
  it('are the default times of the governance page', () => {
    const page = readFileSync(join(root, 'docs/GOVERNANCE.md'), 'utf8');
    const [, defaults] = page.match(/"retention": (\{[^}]+\})/)!;
    expect(JSON.parse(defaults!)).toEqual(Object.fromEntries(kept.map(([kind, days]) => [`${kind}_days`, days])));
  });

  it.if(existsSync(code))('are the default times of the server', () => {
    const days = Object.fromEntries([...readFileSync(code, 'utf8').matchAll(/default(\w+)Days\s+= (\d+)/g)].map(([, kind, count]) => [kind!.toLowerCase(), Number(count)]));
    expect(days).toEqual(keptDays);
  });
});

describe('the example of who opens what', () => {
  it('has a repository for each answer', () => {
    expect(new Set(repositories.map(({ github, rules }) => `${github} ${rules}`)).size).toBe(4);
  });
});
