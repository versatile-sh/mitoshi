import { useState } from 'react';
import { SectionHead, Screen, Segmented } from '@/components/ui';
import { hotplug } from '@/lib/copy';
import { clock, resources, stepsOfShard3, jobSeconds, share } from '@/lib/sample';

type View = 'before' | 'after';

const views: { value: View; label: string }[] = [
  { value: 'before', label: 'Before' },
  { value: 'after', label: 'After the next run' },
];

type Line = { sign: '+' | ' '; text: string };

const diff: Line[] = [
  { sign: ' ', text: 'permissions:' },
  { sign: ' ', text: '  contents: read' },
  { sign: '+', text: '  actions: read' },
  { sign: ' ', text: 'steps:' },
  { sign: '+', text: '  - uses: versatile-sh/mitoshi/action@main' },
  { sign: '+', text: '    with:' },
  { sign: '+', text: '      setup-go: "true"' },
  { sign: ' ', text: '  - run: go test -json ./... | tee test.json' },
  { sign: '+', text: '  - uses: versatile-sh/mitoshi/action@main' },
  { sign: '+', text: '    if: always()' },
  { sign: '+', text: '    with:' },
  { sign: '+', text: '      command: stop' },
];

const peakCpu = Math.max(...resources.cpu);
const peakMemory = Math.max(...resources.memory);
const noSample = 'No sample';

const peaks: { cpu: string; memory: string }[] = [
  { cpu: noSample, memory: '' },
  { cpu: '9%', memory: '0.3 GB' },
  { cpu: '21%', memory: '0.5 GB' },
  { cpu: '64%', memory: '1.4 GB' },
  { cpu: `${peakCpu}%`, memory: `${peakMemory} GB` },
];

/** The two edits that add the sampler to an existing job, and the step table before and after the next run, with a gap where a step was too short to be sampled. */
export function Hotplug() {
  const [view, setView] = useState<View>('after');
  const after = view === 'after';
  return (
    <section id="hotplug" className="section" aria-labelledby="hotplug-title">
      <div className="frame">
        <SectionHead id="hotplug-title" title={hotplug.title} lead={hotplug.lead} />
        <div className="hotplug">
          <figure className="diff">
            <figcaption>.github/workflows/ci.yml</figcaption>
            <pre aria-label="Workflow changes: lines that start with a plus are added">
              <code>
                {diff.map((line, i) => (
                  <span key={i} className={line.sign === '+' ? 'diff-line diff-add' : 'diff-line'}>
                    <span className="diff-sign" aria-hidden="true">
                      {line.sign}
                    </span>
                    {line.text}
                  </span>
                ))}
              </code>
            </pre>
            <p className="diff-note">{hotplug.note}</p>
          </figure>
          <div className="hotplug-view">
            <Segmented label="Step table" value={view} options={views} onChange={setView} />
            <Screen title="Run #184 › Tests › Steps">
              <table className="step-table" data-after={after || undefined}>
                <caption className="sr-only">Steps of the tests job, with CPU and memory peaks after the sampler ran</caption>
                <thead>
                  <tr>
                    <th scope="col">Step</th>
                    <th scope="col">Time</th>
                    <th scope="col">Share</th>
                    <th scope="col" aria-hidden={!after}>
                      CPU peak
                    </th>
                    <th scope="col" aria-hidden={!after}>
                      Memory peak
                    </th>
                  </tr>
                </thead>
                <tbody>
                  {stepsOfShard3.map((s, i) => {
                    const p = peaks[i]!;
                    const gap = p.cpu === noSample;
                    return (
                      <tr key={s.name}>
                        <th scope="row">{s.name}</th>
                        <td>{clock(s.seconds)}</td>
                        <td>{share(s.seconds)}%</td>
                        <td className={gap ? 'cell-gap' : undefined} aria-hidden={!after}>
                          {p.cpu}
                        </td>
                        <td className={gap ? 'cell-gap' : undefined} aria-hidden={!after}>
                          {gap ? 'Runs before the sampler starts' : p.memory}
                        </td>
                      </tr>
                    );
                  })}
                </tbody>
                <tfoot>
                  <tr>
                    <th scope="row">Job</th>
                    <td>{clock(jobSeconds)}</td>
                    <td>100%</td>
                    <td aria-hidden={!after} />
                    <td aria-hidden={!after} />
                  </tr>
                </tfoot>
              </table>
            </Screen>
          </div>
        </div>
      </div>
    </section>
  );
}
