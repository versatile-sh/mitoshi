import raw from './run.json';

export type Step = { name: string; start: number; end: number };
export type Job = { name: string; queued: number; start: number; end: number; result: string; steps: Step[] };
export type Tally = { waiting: number; running: number; passed: number; stopped: number; failed: number };

type RawJob = [name: string, queued: number, start: number, end: number, result: string, steps: number[][]];

const longest = 'portability (macos-15-intel, darwin, 3, 0)';
const chain = ['changes', longest, 'portability-check (darwin)'];

/** The jobs of one real run of versatile-sh/vtc in the order they started; times are seconds since the run was created. */
export const jobs: Job[] = (raw.jobs as RawJob[]).map(([name, queued, start, end, result, steps]) => ({
  name,
  queued,
  start,
  end,
  result,
  steps: steps.map(([step, from, to]) => ({ name: raw.names[step!]!, start: from!, end: to! })),
}));

export const wall = Math.max(...jobs.map((job) => job.end));
export const runId = 50322554217;
export const runUrl = `https://github.com/versatile-sh/vtc/actions/runs/${runId}/attempts/1`;
export const slowest = jobs.findIndex((job) => job.name === longest);

/** The moment every job but the slowest one and the checks behind it was over. */
export const aloneFrom = Math.max(...jobs.filter((job) => job.end < jobs[slowest]!.end).map((job) => job.end));
export const aloneFor = jobs[slowest]!.end - aloneFrom;

/** Whether the job is one of the three that set when the run ended. */
export const onPath = (job: Job): boolean => chain.includes(job.name);

const prep = /^(Set up job|Complete job|Post |actions\/|jdx\/|\.\/action\/)/;

/** What a step is drawn as: on the chain that set the end of the run, preparation, or work. */
export const toneOf = (job: Job, step: Step): 'path' | 'prep' | 'work' => (onPath(job) ? 'path' : prep.test(step.name) ? 'prep' : 'work');

/** Seconds as the product writes them: 31m 27s, 7s. */
export function clock(seconds: number): string {
  const whole = Math.round(seconds);
  return whole < 60 ? `${whole}s` : `${Math.floor(whole / 60)}m ${String(whole % 60).padStart(2, '0')}s`;
}

/** How many jobs are in each state at one second of the run. */
export function tallyAt(second: number): Tally {
  const tally: Tally = { waiting: 0, running: 0, passed: 0, stopped: 0, failed: 0 };
  for (const job of jobs) {
    if (second < job.queued) continue;
    if (second < job.start) tally.waiting++;
    else if (second < job.end) tally.running++;
    else if (job.result === 'success') tally.passed++;
    else if (job.result === 'failure') tally.failed++;
    else tally.stopped++;
  }
  return tally;
}

/** The step a job is in at one second, or undefined between two steps. */
export function stepAt(job: Job, second: number): Step | undefined {
  return job.steps.find((step) => second >= step.start && second < step.end);
}
