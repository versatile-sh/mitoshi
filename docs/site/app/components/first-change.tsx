import { useState, type CSSProperties } from 'react';
import { Minutes } from '@/components/minutes';
import { Legend, percent, RunRows } from '@/components/run-rows';
import { Link } from '@/components/site-link';
import { useText } from '@/lib/text';
import { docRoutes } from '../../src/nav';
import { changes, clock, jobs, slowJob } from '../../src/run';

/** Four changes to the example, the one that saves the most first, and the run as each of them would make it. */
export function FirstChange() {
  const text = useText().first;
  const [index, setIndex] = useState(0);
  const { id, job, end, saved, machines, jobs: after } = changes[index]!;
  return (
    <section id="insights" className="first-change" aria-labelledby="change-title">
      <div className="words">
        <h2 id="change-title">{text.title}</h2>
        <p>{text.text}</p>
      </div>
      <ul className="choices" aria-label={text.choose}>
        {changes.map((item, i) => (
          <li key={item.id}>
            <button type="button" aria-pressed={i === index} onClick={() => setIndex(i)}>
              <strong>
                {clock(item.saved)} <small>{text.saved}</small>
              </strong>{' '}
              <span>{text.changes[item.id].name(item.machines ?? 1)}</span>
            </button>
          </li>
        ))}
      </ul>
      <div className="stage" style={{ '--end': percent(end) } as CSSProperties}>
        <div className="advice" aria-live="polite">
          <h3>{(saved ? text.ends : text.same)(clock(end))}</h3>
          <p>{text.changes[id].text}</p>
          <p>
            {text.note} <Link to={docRoutes.tuning}>{text.yours}</Link>.
          </p>
        </div>
        <div className="stage-plot">
          <RunRows jobs={after} before={jobs} big={slowJob.id} machines={machines ? { [job]: machines } : undefined} />
          <div className="freed" aria-hidden="true" />
        </div>
        <div className="run-axis">
          <Minutes />
        </div>
        <Legend of={['wait', 'ready', 'work', 'bad', 'was']} />
      </div>
    </section>
  );
}
