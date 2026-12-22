import { describe, expect, it } from 'bun:test';
import { evenEnd, findings } from '../app/lib/findings';
import { clock, wall } from './run';

const find = (id: string) => findings.find((finding) => finding.id === id)!;
const total = (id: string) => find(id).marks.reduce((sum, mark) => sum + mark.to - mark.from, 0);

describe('the findings on the landing page', () => {
  it('gain what the slowest shard is above its mean', () => {
    expect(find('macos').gain).toBe('16m 24s');
    expect(find('windows').gain).toBe('8m 37s');
  });

  it('point at the waits, builds and setups that they count', () => {
    expect([find('queue').marks.length, total('queue')]).toEqual([10, 3307]);
    expect([find('build').marks.length, total('build')]).toEqual([10, 539]);
    expect(total('setup')).toBe(210);
  });

  it('end the run with the last job outside the shards once they are even', () => {
    expect(clock(evenEnd)).toBe('18m 33s');
    expect(clock(wall - evenEnd)).toBe('12m 54s');
  });
});
