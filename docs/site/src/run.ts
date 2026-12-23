type Kind = 'ready' | 'work';
export type JobId = 'install' | 'lint' | 'types' | 'unit' | 'build' | 'api' | 'image' | 'browser' | 'preview' | 'checks';
export type Result = 'passed' | 'failed' | 'skipped';

const kinds = {
  setUp: 'ready',
  code: 'ready',
  node: 'ready',
  docker: 'ready',
  install: 'ready',
  restore: 'ready',
  keep: 'ready',
  linter: 'work',
  types: 'work',
  unit: 'work',
  build: 'work',
  keepBuild: 'ready',
  database: 'ready',
  api: 'work',
  image: 'work',
  keepImage: 'ready',
  browser: 'ready',
  shop: 'ready',
  tests: 'work',
  report: 'ready',
  others: 'work',
  done: 'ready',
} satisfies Record<string, Kind>;

export type StepId = keyof typeof kinds;
export type Step = { id: StepId; kind: Kind; start: number; end: number };
export type Job = { id: JobId; free: number; start: number; end: number; result: Result; steps: Step[] };
export type Part = { kind: 'wait' | Kind | 'bad'; from: number; to: number };
export type Tally = { waiting: number; running: number; passed: number; failed: number; skipped: number };

type Plan = { id: JobId; after: JobId[]; wait?: number; result?: Result; steps?: [StepId, number][] };

const shop: Plan[] = [
  { id: 'install', after: [], wait: 6, steps: [['setUp', 2], ['code', 4], ['node', 5], ['install', 58], ['keep', 2], ['done', 1]] },
  { id: 'lint', after: ['install'], wait: 4, steps: [['setUp', 2], ['code', 3], ['node', 4], ['restore', 6], ['linter', 35], ['done', 2]] },
  { id: 'types', after: ['install'], wait: 5, steps: [['setUp', 2], ['code', 3], ['node', 4], ['restore', 6], ['types', 47], ['done', 2]] },
  { id: 'unit', after: ['install'], wait: 4, steps: [['setUp', 2], ['code', 3], ['node', 4], ['restore', 6], ['unit', 148], ['report', 2], ['done', 1]] },
  { id: 'build', after: ['install'], wait: 6, steps: [['setUp', 2], ['code', 3], ['node', 4], ['restore', 6], ['build', 114], ['keepBuild', 8], ['done', 1]] },
  { id: 'api', after: ['build'], wait: 41, steps: [['setUp', 2], ['code', 3], ['node', 4], ['restore', 6], ['database', 21], ['api', 146], ['report', 2], ['done', 1]] },
  { id: 'image', after: ['build'], wait: 8, steps: [['setUp', 2], ['code', 3], ['docker', 9], ['image', 129], ['keepImage', 7], ['done', 1]] },
  { id: 'browser', after: ['build'], wait: 5, result: 'failed', steps: [['setUp', 2], ['code', 5], ['node', 4], ['install', 61], ['browser', 33], ['shop', 11], ['tests', 583], ['report', 8], ['done', 1]] },
  { id: 'preview', after: ['browser', 'api', 'image'], result: 'skipped' },
  { id: 'checks', after: ['lint', 'types', 'unit', 'browser', 'preview'], wait: 3, result: 'failed', steps: [['setUp', 2], ['others', 3], ['done', 1]] },
];

function schedule(plans: Plan[]): Job[] {
  const ends = new Map<JobId, number>();
  return plans.map(({ id, after, wait = 0, result = 'passed', steps = [] }) => {
    const free = Math.max(0, ...after.map((need) => ends.get(need)!));
    let at = free + wait;
    const start = at;
    const ran = steps.map(([step, seconds]) => ({ id: step, kind: kinds[step], start: at, end: (at += seconds) }));
    ends.set(id, at);
    return { id, free, start, end: at, result, steps: ran };
  });
}

const endOf = (jobs: Job[]): number => Math.max(...jobs.map((job) => job.end));

/** How long a job or a step took. */
export const lengthOf = ({ start, end }: { start: number; end: number }): number => end - start;

/** The example of the site: one run of an online shop, its times in seconds from the start of the run. */
export const jobs: Job[] = schedule(shop);
export const wall: number = endOf(jobs);

/** The tests that ran in the browser, and how many of them broke. */
export const browserTests = { all: 148, broken: 1 };

/** Every test of the run, and the runs before it in which the broken one passed. */
export const everyTest = { all: 844, before: 47 };

export const jobOf = (id: JobId): Job => jobs.find((job) => job.id === id)!;

/** The job that decided how long the run took, and its longest step. */
export const slowJob: Job = jobOf('browser');
export const slowStep: Step = slowJob.steps.reduce((a, b) => (lengthOf(b) > lengthOf(a) ? b : a));

/** The share of that step in a longer time, in whole percent. */
export const slowShare = (of: number): number => Math.round((lengthOf(slowStep) / of) * 100);

/** The moment every other job that did work was over, and how long the slow one ran on by itself. */
export const aloneFrom: number = Math.max(...jobs.filter((job) => job.end < slowJob.end).map((job) => job.end));
export const aloneFor: number = slowJob.end - aloneFrom;

/** The parts of a bar: steps of one kind that follow each other are one part, and what comes after a failed step is red. */
export function partsOf(job: Job): Part[] {
  const broken = job.result === 'failed' ? Math.max(...job.steps.filter((step) => step.kind === 'work').map((step) => step.end)) : Infinity;
  const parts: Part[] = job.start > job.free ? [{ kind: 'wait', from: job.free, to: job.start }] : [];
  for (const { kind, start, end } of job.steps) {
    const shown = start >= broken ? 'bad' : kind;
    const last = parts.at(-1);
    if (last?.kind === shown) last.to = end;
    else parts.push({ kind: shown, from: start, to: end });
  }
  return parts;
}

const machines = 5;
const slowestPart = 1.1;

function change(id: JobId, edit: (plan: Plan) => Partial<Plan>): Job[] {
  return schedule(shop.map((plan) => (plan.id === id ? { ...plan, ...edit(plan) } : plan)));
}

function steps(edit: (step: StepId, seconds: number) => [StepId, number]) {
  return (plan: Plan): Partial<Plan> => ({ steps: plan.steps!.map(([step, seconds]) => edit(step, seconds)) });
}

/** The run with the browser tests on several machines, the slowest a tenth above the mean, as the tuning model of Mitoshi takes it. */
export function splitOver(count: number): Job[] {
  return change('browser', steps((step, seconds) => [step, step === 'tests' ? (seconds / count) * slowestPart : seconds]));
}

export type Change = { id: 'split' | 'cache' | 'image' | 'machine'; job: JobId; jobs: Job[]; end: number; saved: number; machines?: number };

function changed(id: Change['id'], job: JobId, after: Job[]): Change {
  const end = endOf(after);
  return { id, job, jobs: after, end, saved: wall - end };
}

/** Four changes to the example and what the run becomes with each of them, the one that saves the most first. */
export const changes: Change[] = [
  { ...changed('split', 'browser', splitOver(machines)), machines },
  changed('cache', 'browser', change('browser', steps((step, seconds) => (step === 'install' ? ['restore', 6] : [step, seconds])))),
  changed('image', 'image', change('image', steps((step, seconds) => [step, step === 'image' ? 0 : seconds]))),
  changed('machine', 'api', change('api', () => ({ wait: 5 }))),
];

/** Seconds as the product writes them, 15m 44s or 7s, in one piece that no line breaks. */
export function clock(seconds: number): string {
  const whole = Math.round(seconds);
  return whole < 60 ? `${whole}s` : `${Math.floor(whole / 60)}m\u00a0${String(whole % 60).padStart(2, '0')}s`;
}

/** How many jobs are in each state at one second of the run. */
export function tallyAt(second: number): Tally {
  const tally: Tally = { waiting: 0, running: 0, passed: 0, failed: 0, skipped: 0 };
  for (const job of jobs) {
    if (second < job.free) continue;
    if (second < job.start) tally.waiting++;
    else if (second < job.end) tally.running++;
    else tally[job.result]++;
  }
  return tally;
}

/** The step a job is in at one second, or undefined before and after it. */
export function stepAt(job: Job, second: number): Step | undefined {
  return job.steps.find((step) => second >= step.start && second < step.end);
}
