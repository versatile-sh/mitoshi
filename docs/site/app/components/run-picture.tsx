import { aloneFor, aloneFrom, clock, jobs, onPath, slowest, wall, type Job, type Step } from '../../src/run';

const prep = /^(Set up job|Complete job|Post |actions\/|jdx\/|\.\/action\/)/;
const row = (index: number) => jobs.length - index - 0.5;
const line = (index: number, from: number, to: number) => `M${from} ${row(index)}h${+Math.max(to - from - 1, 0.6).toFixed(1)}`;

function draw(keep: (job: Job, step: Step) => boolean): string {
  return jobs.map((job, index) => job.steps.map((step) => (keep(job, step) ? line(index, step.start, step.end) : '')).join('')).join('');
}

const failed = (job: Job) => job.result === 'failure';
const shapes = {
  wait: jobs.map((job, index) => (job.start > job.queued ? line(index, job.queued, job.start) : '')).join(''),
  prep: draw((job, step) => !onPath(job) && !failed(job) && prep.test(step.name)),
  work: draw((job, step) => !onPath(job) && !failed(job) && !prep.test(step.name)),
  path: draw((job) => onPath(job) && !failed(job)),
  bad: jobs.map((job, index) => (failed(job) ? line(index, job.start, job.end) : '')).join(''),
};
const box = `0 0 ${wall} ${jobs.length}`;
const percent = (part: number, whole: number) => `${+((part / whole) * 100).toFixed(2)}%`;

/** The shape of the whole run in one tone, always on screen. */
export function RunShape() {
  return (
    <svg className="run-ghost" viewBox={box} preserveAspectRatio="none" aria-hidden="true">
      <path d={shapes.prep + shapes.work + shapes.path + shapes.bad} />
    </svg>
  );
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
          const kind = index === slowest ? 'long' : failed(job) ? 'bad' : job.name.length < 20 ? undefined : job.end > wall * 0.4 ? 'reach' : 'wide';
          return (
            <li key={job.name} data-kind={kind} data-late={late || undefined} style={{ '--x': percent(late ? wall - job.start : job.end, wall), '--y': percent(index, jobs.length) } as React.CSSProperties}>
              <span>{job.name}</span> <b>{clock(job.end - job.start)}</b>
              {job.result !== 'success' && <span className="sr-only"> {job.result === 'failure' ? 'failed' : 'stopped at its limit'}</span>}
            </li>
          );
        })}
      </ol>
    </>
  );
}
