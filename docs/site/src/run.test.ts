import { describe, expect, it } from 'bun:test';
import { join } from 'node:path';
import { aloneFor, aloneFrom, changes, clock, jobOf, jobs, partsOf, share, slowJob, slowStep, splitOver, wall } from './run';

const took = ({ start, end }: { start: number; end: number }) => end - start;
const lengthOf = (count: number) => Math.max(...splitOver(count).map((job) => job.end));

describe('the example run', () => {
  it('starts, takes and ends as agreed, job for job', () => {
    expect(jobs.map((job) => [job.id, job.free, job.start - job.free, job.start, took(job), job.end, job.result])).toEqual([
      ['install', 0, 6, 6, 72, 78, 'passed'],
      ['lint', 78, 4, 82, 52, 134, 'passed'],
      ['types', 78, 5, 83, 64, 147, 'passed'],
      ['unit', 78, 4, 82, 166, 248, 'passed'],
      ['build', 78, 6, 84, 138, 222, 'passed'],
      ['api', 222, 41, 263, 185, 448, 'passed'],
      ['image', 222, 8, 230, 151, 381, 'passed'],
      ['browser', 222, 5, 227, 708, 935, 'failed'],
      ['preview', 935, 0, 935, 0, 935, 'skipped'],
      ['checks', 935, 3, 938, 6, 944, 'failed'],
    ]);
  });

  it('took 15m 44s over ten jobs and failed', () => {
    expect(clock(wall)).toBe('15m\u00a044s');
    expect(jobs.filter(({ result }) => result === 'failed').length).toBe(2);
  });

  it('left the browser tests running alone for 8m 07s', () => {
    expect([clock(aloneFrom), clock(aloneFor)]).toEqual(['7m\u00a028s', '8m\u00a007s']);
    expect(jobs.filter(({ start, end }) => start <= aloneFrom && aloneFrom < end)).toEqual([slowJob]);
  });

  it('spent 82% of that job and 62% of the run in one step', () => {
    expect(slowStep.id).toBe('tests');
    expect(clock(took(slowStep))).toBe('9m\u00a043s');
    expect([took(slowJob), wall].map((whole) => Math.round((took(slowStep) / whole) * 100))).toEqual([82, 62]);
  });
});

describe('share', () => {
  it('places a moment on the clock of the whole run', () => {
    expect([share(0), share(jobOf('browser').start), share(wall)]).toEqual([0, 24.05, 100]);
  });

  it('tells how much of a job a change takes away', () => {
    const { saved, job } = changes.find(({ id }) => id === 'split')!;
    expect(share(saved, took(jobOf(job)))).toBe(64.23);
  });
});

describe('partsOf', () => {
  it('tells waiting, getting ready, the work and what came after a failure apart', () => {
    expect(partsOf(slowJob).map(({ kind, from, to }) => [kind, from, to])).toEqual([
      ['wait', 222, 227],
      ['ready', 227, 343],
      ['work', 343, 926],
      ['bad', 926, 935],
    ]);
  });

  it('draws nothing for a job that was skipped', () => {
    expect(partsOf(jobs.find((job) => job.result === 'skipped')!)).toEqual([]);
  });
});

describe('the changes to the example', () => {
  it('stand in the order of what they save', () => {
    expect(changes.map(({ id, saved, end }) => [id, clock(saved), clock(end)])).toEqual([
      ['split', '7m\u00a035s', '8m\u00a009s'],
      ['cache', '55s', '14m\u00a049s'],
      ['image', '0s', '15m\u00a044s'],
      ['machine', '0s', '15m\u00a044s'],
    ]);
  });

  it('use as many machines as Mitoshi would: the fewest within a tenth of the best', () => {
    const counts = [2, 3, 4, 5, 6, 7, 8];
    const best = Math.min(...counts.map(lengthOf));
    expect(counts.find((count) => lengthOf(count) <= best * 1.1)).toBe(changes[0]!.machines!);
  });

  it('take the slowest part a tenth above the mean, as the tuning model does', async () => {
    const model = Bun.file(join(import.meta.dir, '../../../internal/tuning/edit.go'));
    if (!(await model.exists())) return;
    expect(/evenSkew\s*=\s*([\d.]+)/.exec(await model.text())?.[1]).toBe('1.1');
    const tests = splitOver(2).find((job) => job.id === 'browser')!.steps.find((step) => step.id === 'tests')!;
    expect(took(tests)).toBeCloseTo((583 / 2) * 1.1, 5);
  });
});
