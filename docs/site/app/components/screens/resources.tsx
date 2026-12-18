import { useState } from 'react';
import { Screen } from '@/components/ui';
import { clock, failingTest, processes, resources, resourceUnits, sampleCount } from '@/lib/sample';

const last = sampleCount - 1;
const stepSeconds = 410;
const x = (i: number) => (i / last) * 100;
const polygon = (values: number[], max: number) => `${values.map((v, i) => `${x(i)}% ${100 - (v / max) * 100}%`).join(', ')}, 100% 100%, 0% 100%`;
const points = (values: number[], max: number) => values.map((v, i) => `${i},${100 - (v / max) * 100}`).join(' ');
const memoryMax = 7;
const diskMax = 100;

/** Step, processes, tests: CPU, memory and disk aligned on one timeline that you scrub, and the process behind the failing test. */
export function ResourcesScreen() {
  const [at, setAt] = useState(31);
  const [chosen, setChosen] = useState<number | null>(null);
  const seconds = Math.round((at / last) * stepSeconds);
  const picked = processes.find((p) => p.id === chosen);
  return (
    <Screen title="Run tests › Processes · shard 3">
      <div className="charts" style={{ '--at': x(at) } as React.CSSProperties}>
        <div className="chart">
          <span className="chart-label">CPU</span>
          <div className="chart-plot" role="img" aria-label="CPU use over the Run tests step, between 30 and 98 percent after the first minute">
            <span className="area" style={{ clipPath: `polygon(${polygon(resources.cpu, 100)})` }} />
            <svg viewBox={`0 0 ${last} 100`} preserveAspectRatio="none" aria-hidden="true">
              <polyline points={points(resources.cpu, 100)} className="line" />
            </svg>
          </div>
          <span className="chart-value">
            {resources.cpu[at]}
            {resourceUnits.cpu}
          </span>
        </div>
        <div className="chart">
          <span className="chart-label">Memory</span>
          <div className="chart-plot" role="img" aria-label="Memory use rising from about 1 to about 3.5 gigabytes over the step">
            <span className="area area-soft" style={{ clipPath: `polygon(${polygon(resources.memory, memoryMax)})` }} />
            <svg viewBox={`0 0 ${last} 100`} preserveAspectRatio="none" aria-hidden="true">
              <polyline points={points(resources.memory, memoryMax)} className="line line-bold" />
            </svg>
          </div>
          <span className="chart-value">
            {resources.memory[at]}
            {resourceUnits.memory}
          </span>
        </div>
        <div className="chart">
          <span className="chart-label">Disk</span>
          <div className="chart-plot chart-bars" role="img" aria-label="Disk throughput, mostly low with a spike every eleven samples">
            {resources.disk.map((v, i) => (
              <span key={i} className="bar" style={{ height: `${Math.max(2, (v / diskMax) * 100)}%` }} />
            ))}
          </div>
          <span className="chart-value">
            {resources.disk[at]}
            {resourceUnits.disk}
          </span>
        </div>
      </div>

      <div className="scrub">
        <label htmlFor="scrub-input">
          Sample at <strong>+{clock(seconds)}</strong> of Run tests
        </label>
        <input id="scrub-input" type="range" min={0} max={last} value={at} onChange={(event) => setAt(Number(event.target.value))} aria-valuetext={`${clock(seconds)} into the step: CPU ${resources.cpu[at]} percent, memory ${resources.memory[at]} gigabytes, disk ${resources.disk[at]} megabytes per second`} />
      </div>

      <table className="procs">
        <caption className="sr-only">Heaviest process groups of the step. Select one to see which test it ran.</caption>
        <thead>
          <tr>
            <th scope="col">Process group</th>
            <th scope="col">CPU share</th>
            <th scope="col">Peak memory</th>
          </tr>
        </thead>
        <tbody>
          {processes.map((p) => (
            <tr key={p.id} data-selected={p.id === chosen || undefined}>
              <th scope="row">
                <button type="button" aria-pressed={p.id === chosen} onClick={() => setChosen(p.id === chosen ? null : p.id)}>
                  {p.name}
                </button>
              </th>
              <td>{p.cpu}%</td>
              <td>{p.memory} GB</td>
            </tr>
          ))}
        </tbody>
      </table>
      <p className="proc-detail" aria-live="polite">
        {picked === undefined
          ? 'Select checkout.test to see what it was running.'
          : picked.test
            ? `${picked.name} ran ${failingTest.name}, which failed at ${failingTest.file}:${failingTest.line} with “${failingTest.message}”.`
            : `${picked.name} ran no test of this step.`}
      </p>
    </Screen>
  );
}
