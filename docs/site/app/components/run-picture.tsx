import { aloneFor, aloneFrom, clock, jobs, slowest, toneOf, wall, type Job } from '../../src/run';

const row = (index: number) => jobs.length - index - 0.5;
const line = (index: number, from: number, to: number) => `M${from} ${row(index)}h${+Math.max(to - from - 1, 0.6).toFixed(1)}`;

const failed = (job: Job) => job.result === 'failure';

function draw(tone: ReturnType<typeof toneOf>): string {
  return jobs.map((job, index) => job.steps.map((step) => (!failed(job) && toneOf(job, step) === tone ? line(index, step.start, step.end) : '')).join('')).join('');
}

const shapes = {
  wait: jobs.map((job, index) => (job.start > job.queued ? line(index, job.queued, job.start) : '')).join(''),
  prep: draw('prep'),
  work: draw('work'),
  path: draw('path'),
  bad: jobs.map((job, index) => (failed(job) ? line(index, job.start, job.end) : '')).join(''),
};
const box = `0 0 ${wall} ${jobs.length}`;
const percent = (part: number, whole: number) => `${+((part / whole) * 100).toFixed(2)}%`;

/** The shape of the whole run in one tone. */
export function RunShape() {
  return (
    <svg className="run-ghost" viewBox={box} preserveAspectRatio="none" aria-hidden="true">
      <path d={shapes.prep + shapes.work + shapes.path + shapes.bad} />
    </svg>
  );
}

const words = 0.6359;

/** The width of the drawing in rem from which the label of a job ends before the words that stand on minute 20. */
function room(job: Job, index: number): number {
  const above = jobs.length - index < 4;
  return above ? 0 : (job.name.length * 0.39 + 3.1) / (words - job.end / wall);
}

function kindOf(job: Job, index: number): string | undefined {
  if (index === slowest) return 'long';
  if (failed(job)) return 'bad';
  const least = room(job, index);
  return least > 84 ? 'mute' : least > 43 ? 'wide' : undefined;
}

/** The run in full tone with the name and the duration of every job, which is also its accessible list. */
export function RunPicture() {
  return (
    <>
      <svg className="run-lit" viewBox={box} preserveAspectRatio="none" aria-hidden="true">
        <path className="wait" d={shapes.wait} />
        <path className="prep" d={shapes.prep} />
        <path className="work" d={shapes.work} />
        <path className="path" d={shapes.path} />
        <path className="bad" d={shapes.bad} />
      </svg>
      <span className="run-alone" style={{ '--x': percent(aloneFrom, wall), '--w': percent(aloneFor, wall), '--y': percent(slowest, jobs.length) } as React.CSSProperties} />
      <ol className="run-jobs" aria-label="The jobs of this run in the order they started">
        {jobs.map((job, index) => {
          const late = job.start > wall * 0.9;
          return (
            <li key={job.name} data-kind={kindOf(job, index)} data-late={late || undefined} style={{ '--x': percent(late ? wall - job.start : job.end, wall), '--y': percent(index, jobs.length) } as React.CSSProperties}>
              <span>{job.name}</span> <b>{clock(job.end - job.start)}</b>
              {job.result !== 'success' && <span className="sr-only"> {job.result === 'failure' ? 'failed' : 'stopped at its limit'}</span>}
            </li>
          );
        })}
      </ol>
    </>
  );
}
