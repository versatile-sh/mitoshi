import { useState } from 'react';
import { Minutes } from '@/components/minutes';
import { Link } from '@/components/site-link';
import { docRoutes } from '../../src/nav';
import { clock, jobs, slowest, wall } from '../../src/run';
import readings from '../../src/readings.json';

type Reading = [second: number, cpu: number, memory: number];

const job = jobs[slowest]!;
const longest = job.steps.reduce((a, b) => (b.end - b.start > a.end - a.start ? b : a));
const points = readings as Reading[];
const percent = (second: number) => `${+((second / wall) * 100).toFixed(2)}%`;
const share = Math.round(((longest.end - longest.start) / (job.end - job.start)) * 100);

function area(value: (point: Reading) => number): string {
  const line = points.map((point) => `${point[0]} ${100 - value(point)}`).join('L');
  return `M${line}V100H${points[0]![0]}z`;
}

const charts = [
  { name: 'CPU', shape: area((point) => point[1]), at: (point: Reading) => point[1] },
  { name: 'Memory', shape: area((point) => point[2]), at: (point: Reading) => point[2] },
];

/** The slowest job opened: every step on the clock of the run, with the machine under it. */
export function OneStep() {
  const [near, setNear] = useState<Reading | null>(null);
  return (
    <section id="step" className="one-step" aria-labelledby="step-title">
      <div className="words">
        <h2 id="step-title">One step took 26 of those 30 minutes.</h2>
        <p>
          Open a job and every step has its time and its share. <Link to={docRoutes.sampler}>Add the sampler</Link>, one step in the job, and the CPU, memory, disk and processes of the runner appear under it.
        </p>
      </div>
      <ol className="steps" aria-label={`The steps of ${job.name}`}>
        {job.steps.map((step) => (
          <li
            key={step.name + step.start}
            data-long={step === longest || undefined}
            data-late={step.start > wall / 2 || undefined}
            style={{ '--x': percent(step.start), '--w': percent(step.end - step.start), '--r': percent(wall - step.start) } as React.CSSProperties}
          >
            <span>
              {step.name}{' '}
              <b>
                {clock(step.end - step.start)}
                {step === longest && <em>{share}% of the job</em>}
              </b>
            </span>
          </li>
        ))}
      </ol>
      <div
        className="machine"
        onPointerMove={(event) => {
          const box = event.currentTarget.getBoundingClientRect();
          const second = ((event.clientX - box.left) / box.width) * wall;
          setNear(points.reduce((a, b) => (Math.abs(b[0] - second) < Math.abs(a[0] - second) ? b : a)));
        }}
        onPointerLeave={() => setNear(null)}
      >
        {charts.map((chart) => (
          <figure key={chart.name}>
            <figcaption>{chart.name}</figcaption>
            <svg viewBox={`0 0 ${wall} 100`} preserveAspectRatio="none" aria-hidden="true">
              <path d={chart.shape} />
            </svg>
            {near && (
              <span className="reading" style={{ left: percent(near[0]) }}>
                {chart.at(near)}%
              </span>
            )}
          </figure>
        ))}
      </div>
      <div className="run-axis">
        <Minutes />
      </div>
      <p className="note">The steps are from the run. It had no sampler, so CPU and memory are sample readings.</p>
    </section>
  );
}
