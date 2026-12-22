import { useState } from 'react';
import { CaretDown } from '@/components/icons';
import { Minutes } from '@/components/minutes';
import { RunShape } from '@/components/run-picture';
import { Link } from '@/components/site-link';
import { findings } from '@/lib/findings';
import { docRoutes } from '../../src/nav';
import { clock, jobs, wall } from '../../src/run';

const percent = (part: number, whole: number) => `${+((part / whole) * 100).toFixed(3)}%`;

/** Six findings of the run, each pointing at its evidence in the same drawing, and the run again with even shards. */
export function FirstChange() {
  const [index, setIndex] = useState(0);
  const [even, setEven] = useState(false);
  const finding = findings[index]!;
  const split = even ? finding.even : undefined;
  return (
    <section id="insights" className="first-change" aria-labelledby="change-title">
      <div className="words">
        <h2 id="change-title">What to change first.</h2>
        <p>
          Mitoshi found 14 things in this run and ranks them. Each one carries its rule, its numbers and what to do. <Link to={docRoutes.diagnosis}>See every detector</Link>.
        </p>
      </div>
      <ul className="findings">
        {findings.map((item, i) => (
          <li key={item.id}>
            <button
              type="button"
              aria-pressed={i === index}
              onClick={() => {
                setIndex(i);
                setEven(false);
              }}
            >
              <strong>{item.gain}</strong>
              <span>
                {item.title}
                <small>{item.target}</small>
              </span>
              <CaretDown />
            </button>
          </li>
        ))}
      </ul>
      <div className="stage">
        <div className="evidence">
          <RunShape />
          {finding.marks.map((mark) => (
            <i
              key={`${finding.id}-${mark.lane}`}
              style={
                {
                  bottom: percent(mark.lane, jobs.length),
                  left: percent(mark.from, wall),
                  width: percent(mark.to - mark.from, wall),
                  transform: split ? `scaleX(${(split.mean / (mark.to - mark.from)).toFixed(4)})` : undefined,
                } as React.CSSProperties
              }
            />
          ))}
          <div className="run-end" aria-hidden="true" style={{ transform: `translateX(${percent((split?.end ?? wall) - wall, wall)})` }}>
            <span>The run ends at {clock(split?.end ?? wall)}</span>
          </div>
        </div>
        <div className="run-axis">
          <Minutes />
        </div>
      </div>
      <div className="advice" aria-live="polite">
        <p>{finding.action}</p>
        {finding.even && (
          <p>
            <button type="button" className="btn btn-secondary" aria-pressed={even} onClick={() => setEven(!even)}>
              {even ? 'Show the run as it was' : 'Split them evenly'}
            </button>
            {even && <span>{finding.even.text} Modelled from the recorded times.</span>}
          </p>
        )}
      </div>
    </section>
  );
}
