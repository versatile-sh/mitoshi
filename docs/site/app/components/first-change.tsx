import { useState } from 'react';
import { jobIcons } from '@/components/run-icons';
import { Link } from '@/components/site-link';
import { Clay, Count, Part, playOnce, Swap, vars } from '@/kit';
import { clay } from '@/kit/clay-pieces';
import { useText } from '@/lib/text';
import { docRoutes } from '../../src/nav';
import { changes, clock, jobOf, lengthOf, share, wall, type Change } from '../../src/run';

const drawn = Object.keys(jobIcons) as (keyof typeof jobIcons)[];
const worthDrawing = 10;

const glyphs = Object.fromEntries(
  drawn.map((id) => {
    const Glyph = jobIcons[id];
    return [id, <Glyph key={id} />];
  }),
);

const { jobs: apart, job: longest, machines } = changes.find((change) => change.machines)!;
const each = apart.find(({ id }) => id === longest)!;

/** The long piece cut into one thin piece for each machine, side by side. */
const Machines = () => (
  <span className="bar-machines" style={vars({ '--from': share(each.start), '--long': share(lengthOf(each)), '--of': machines! })}>
    {Array.from({ length: machines! }, (_, index) => (
      <span key={index} className="k-roll" data-tone="pigment" style={vars({ '--i': index })} />
    ))}
  </span>
);

/** The jobs that the changes touch, one groove each on one clock, as long as the job was. What a change saves is the empty part, and the flag stands where the run ends. */
function Bars({ change }: { change: Change }) {
  const text = useText().run;
  return (
    <ol className="bars" aria-label={text.rows}>
      {drawn.map((id) => {
        const was = jobOf(id);
        const now = change.jobs.find((job) => job.id === id)!;
        const from = was.start - was.free < worthDrawing ? was.start : was.free;
        return (
          <li key={id} data-job={id} data-changed={change.job === id || undefined} data-apart={(change.job === id && change.machines) || undefined}>
            <span className="bar-name">
              {glyphs[id]} {text.jobs[id]}
            </span>
            <Count className="bar-time">{clock(lengthOf(now))}</Count>
            <span className="bar" aria-hidden="true">
              <span className="k-groove" style={vars({ '--from': share(from), '--long': share(was.end - from) })}>
                <span className="bar-piece" style={vars({ '--gap': share(was.start - from), '--slide': share(now.end - was.end, lengthOf(was)) })}>
                  <span className="k-roll" />
                  <span className="k-roll" data-tone="pigment" />
                </span>
              </span>
              {id === longest ? (
                <>
                  <Machines />
                  <span className="bar-end" style={vars({ '--end': share(change.end) })}>
                    <Clay piece={clay.flagTiny} size="var(--flag)" />
                  </span>
                </>
              ) : null}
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
    <Part
      id="insights"
      className="k-wide first-change"
      title={text.title}
      say={
        <>
          {text.text} <Link to={docRoutes.tuning}>{text.yours}</Link>.
        </>
      }
    >
      <div className="k-stage fix" ref={playOnce}>
        <ul className="choices" aria-label={text.choose}>
          {changes.map((item, i) => (
            <li key={item.id}>
              <button type="button" className="k-slab" data-tone={i === index ? 'pigment' : undefined} aria-pressed={i === index} onClick={() => setIndex(i)}>
                <span>{text.changes[item.id].name(item.machines ?? 1)}</span>
                <strong>{item.saved ? `−${clock(item.saved)}` : clock(0)}</strong>
              </button>
            </li>
          ))}
        </ul>
        <div className="outcome" aria-live="polite">
          <Count className="outcome-time">{clock(change.end)}</Count>
          <div>
            <Swap
              value={change.saved ? 'less' : 'same'}
              of={[
                { value: 'less', show: <b>{text.ends(clock(wall))}</b> },
                { value: 'same', show: <b>{text.same}</b> },
              ]}
            />
            <Swap value={change.id} of={changes.map(({ id }) => ({ value: id, show: text.changes[id].text }))} />
          </div>
        </div>
        <Bars change={change} />
      </div>
    </Part>
  );
}
