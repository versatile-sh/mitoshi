import { useState, type CSSProperties } from 'react';
import { jobIcons } from '@/components/run-icons';
import { Link } from '@/components/site-link';
import { useText } from '@/lib/text';
import { docRoutes } from '../../src/nav';
import { changes, clock, jobs, lengthOf, wall, type Change } from '../../src/run';

const drawn = Object.keys(jobIcons) as (keyof typeof jobIcons)[];

const percent = (second: number): string => `${+((second / wall) * 100).toFixed(2)}%`;

/** The jobs that the changes touch, one bar each on one clock; the pale bar behind it is the job before the change. */
function Bars({ change }: { change: Change }) {
  const text = useText().run;
  return (
    <ol className="bars" aria-label={text.rows}>
      {drawn.map((id) => {
        const Glyph = jobIcons[id];
        const was = jobs.find((job) => job.id === id)!;
        const now = change.jobs.find((job) => job.id === id)!;
        const machines = change.job === id ? change.machines : undefined;
        return (
          <li key={id} data-changed={change.job === id || undefined}>
            <span className="bar-name">
              <Glyph /> {text.jobs[id]}
            </span>
            <span className="bar-time">{clock(lengthOf(now))}</span>
            <span className="bar">
              <i className="was" style={{ left: percent(was.start), width: percent(lengthOf(was)) }} />
              <i
                className="now"
                data-machines={machines}
                style={{ left: percent(now.start), width: percent(lengthOf(now)), '--machines': machines } as CSSProperties}
              />
            </span>
          </li>
        );
      })}
    </ol>
  );
}

/** Four changes to the example, the one that saves the most first, and the run as each of them would make it. */
export function FirstChange() {
  const text = useText().first;
  const [index, setIndex] = useState(0);
  const change = changes[index]!;
  return (
    <section id="insights" className="first-change" aria-labelledby="change-title">
      <div className="words">
        <h2 id="change-title">{text.title}</h2>
        <p>
          {text.text} <Link to={docRoutes.tuning}>{text.yours}</Link>.
        </p>
      </div>
      <div className="stage">
        <ul className="choices" aria-label={text.choose}>
          {changes.map((item, i) => (
            <li key={item.id}>
              <button type="button" aria-pressed={i === index} onClick={() => setIndex(i)}>
                <span>{text.changes[item.id].name(item.machines ?? 1)}</span>
                <strong>{item.saved ? `−${clock(item.saved)}` : clock(0)}</strong>
              </button>
            </li>
          ))}
        </ul>
        <div className="outcome">
          <div aria-live="polite">
            <p className="outcome-time">
              <strong>{clock(change.end)}</strong> <span>{change.saved ? text.ends(clock(wall)) : text.same}</span>
            </p>
            <p className="outcome-why">{text.changes[change.id].text}</p>
          </div>
          <Bars change={change} />
        </div>
      </div>
    </section>
  );
}
