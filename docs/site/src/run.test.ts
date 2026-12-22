import { describe, expect, it } from 'bun:test';
import { join } from 'node:path';
import { aloneFor, aloneFrom, clock, jobs, slowest, stepAt, tallyAt, wall } from './run';

const group = (prefix: string) => jobs.filter((job) => job.name.startsWith(prefix)).map((job) => job.end - job.start);
const mean = (list: number[]) => list.reduce((sum, n) => sum + n, 0) / list.length;

describe('the run on the landing page', () => {
  it('is the recorded run, job for job', async () => {
    const file = Bun.file(join(import.meta.dir, '../../../internal/model/testdata/vtc-675-attempt1.run.json'));
    if (!(await file.exists())) return;
    const fixture = (await file.json()) as { created_at: string; jobs: { name: string; started_at: string; completed_at: string }[] };
    const zero = Date.parse(fixture.created_at);
    const real = fixture.jobs.map((job) => [job.name, (Date.parse(job.started_at) - zero) / 1000, (Date.parse(job.completed_at) - zero) / 1000]);
    expect(jobs.map((job) => [job.name, job.start, job.end]).sort()).toEqual(real.sort());
  });

  it('took 31m 27s over 28 jobs and failed', () => {
    expect(jobs).toHaveLength(28);
    expect(clock(wall)).toBe('31m 27s');
    expect(tallyAt(wall)).toEqual({ waiting: 0, running: 0, passed: 25, stopped: 1, failed: 2 });
  });

  it('left one shard running alone for 12m 41s', () => {
    expect(clock(aloneFrom)).toBe('18m 33s');
    expect(clock(aloneFor)).toBe('12m 41s');
    expect(tallyAt(aloneFrom).running).toBe(1);
  });

  it('gave that shard 2.16 times the mean of its group', () => {
    const shards = group('portability (macos');
    expect(Math.max(...shards) / mean(shards)).toBeCloseTo(2.16, 2);
    expect(clock(mean(shards))).toBe('14m 05s');
  });

  it('spent 88% of that shard in one step', () => {
    const job = jobs[slowest]!;
    const step = stepAt(job, 1000)!;
    expect(step.name).toBe('Plan, then run shard 0 of 3');
    expect(Math.round(((step.end - step.start) / (job.end - job.start)) * 100)).toBe(88);
  });
});
