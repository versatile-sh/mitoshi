import { clock, jobs, type Job } from '../../src/run';

export type Mark = { lane: number; from: number; to: number };
export type Finding = { id: string; title: string; target: string; gain: string; action: string; marks: Mark[]; even?: { mean: number; end: number; text: string } };

const lanes = (keep: (job: Job) => boolean): Mark[] => jobs.flatMap((job, lane) => (keep(job) ? [{ lane, from: job.start, to: job.end }] : []));
const mean = (marks: Mark[]) => marks.reduce((sum, mark) => sum + mark.to - mark.from, 0) / marks.length;
const steps = (name: RegExp): Mark[] => jobs.flatMap((job, lane) => job.steps.filter((step) => name.test(step.name)).map((step) => ({ lane, from: step.start, to: step.end })));

const macos = lanes((job) => job.name.startsWith('portability (macos'));
const windows = lanes((job) => job.name.startsWith('portability (windows'));
const waits = jobs.flatMap((job, lane) => (job.start - job.queued >= 60 ? [{ lane, from: job.queued, to: job.start }] : []));

/** The end of the run when the macOS shards share their work evenly: the last job outside that chain. */
export const evenEnd = Math.max(...jobs.filter((job) => !job.name.startsWith('portability')).map((job) => job.end));

/** Six of the fourteen findings that Mitoshi reports for this run, in its order and in its words. */
export const findings: Finding[] = [
  {
    id: 'macos',
    title: 'Shard imbalance: slowest job is 2.16x the group mean',
    target: 'to gain in portability (macos-15-intel)',
    gain: clock(1829 - mean(macos)),
    action: 'Rebalance the 3 sibling jobs so they finish together: the slowest ran 1829 s against a mean of 845 s. Split the work by measured duration, not by file count.',
    marks: macos,
    even: { mean: mean(macos), end: evenEnd, text: `With an even split the run would end at ${clock(evenEnd)}.` },
  },
  {
    id: 'windows',
    title: 'Shard imbalance: slowest job is 2.70x the group mean',
    target: 'to gain in portability (windows-latest)',
    gain: clock(822 - mean(windows)),
    action: 'Rebalance the 4 sibling jobs so they finish together: the slowest ran 822 s against a mean of 305 s. Split the work by measured duration, not by file count.',
    marks: windows,
    even: { mean: mean(windows), end: 1887, text: 'The run would still end at 31m 27s. The macOS shard decides, so it comes first.' },
  },
  {
    id: 'queue',
    title: '10 jobs waited for a runner: 3307 s in total',
    target: 'was the longest wait',
    gain: '10m 28s',
    action: 'Add runner capacity or start fewer jobs at once: 10 jobs waited at least 60 s and the longest wait was 628 s.',
    marks: waits,
  },
  {
    id: 'build',
    title: '10x the same build step: 539 s of runner time',
    target: 'of runner time to gain in Build vtc from this commit',
    gain: '8m 05s',
    action: 'Run the step once and share its result: it ran in 10 jobs for 539 s of runner time in all. Pass the output on through an artifact or a cache.',
    marks: steps(/^Build vtc from this commit$/),
  },
  {
    id: 'setup',
    title: '25x the same setup step: 210 s of runner time',
    target: 'of runner time to gain in actions/setup-go',
    gain: '3m 22s',
    action: 'Run the step once and share its result: it ran in 25 jobs for 210 s of runner time in all. Pass the output on through an artifact or a cache.',
    marks: steps(/^actions\/setup-go$/),
  },
  {
    id: 'cost',
    title: 'Run billed 139 min, about $3.39 at list price',
    target: 'of it went to three macOS shards',
    gain: '$2.73',
    action: 'Review the longest jobs and the most expensive operating systems first.',
    marks: macos,
  },
];
