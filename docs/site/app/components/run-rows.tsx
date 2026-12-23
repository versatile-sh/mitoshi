import type { CSSProperties, ReactNode } from 'react';
import { X } from '@/components/icons';
import { jobIcons } from '@/components/run-icons';
import { useText } from '@/lib/text';
import { clock, partsOf, wall, type Job, type JobId, type Part, type Result } from '../../src/run';

export const percent = (second: number, whole = wall): string => `${+((second / whole) * 100).toFixed(2)}%`;

const styleOf = (vars: Record<`--${string}`, string | number>) => vars as CSSProperties;

/** The parts of one bar, each one told apart by its colour; a red end lies on the part before it. */
export function Parts({ parts, whole = wall }: { parts: Part[]; whole?: number }) {
  return parts.map(({ kind, from, to }, index) => {
    const next = parts[index + 1];
    const end = next?.kind === 'bad' ? next.to : to;
    return <i key={kind + from} className={kind} style={{ [kind === 'bad' ? 'right' : 'left']: percent(kind === 'bad' ? whole - to : from, whole), width: percent(end - from, whole) }} />;
  });
}

type RowProps = { icon?: ReactNode; name: string; time: ReactNode; from: string; to: string; result?: Result; machines?: number; big?: boolean; under?: ReactNode; children?: ReactNode };

/** One row of a drawing: a glyph and a name at the left, the bar, and the time where the bar ends. */
export function Row({ icon, name, time, from, to, result, machines, big, under, children }: RowProps) {
  const text = useText().run.states;
  return (
    <li className="row" data-result={result} data-big={big || undefined} style={styleOf({ '--from': from, '--to': to })}>
      <span className="row-name">
        {icon} {name}
      </span>
      {under}
      <span className="row-bar" data-machines={machines} style={machines ? styleOf({ '--machines': machines }) : undefined}>
        {children}
      </span>
      <span className="row-time">
        {time}
        {result === 'failed' && (
          <>
            <X /> <span className="sr-only">{text.failed}</span>
          </>
        )}
      </span>
    </li>
  );
}

/** The jobs of a run, one row each, on one clock; `before` leaves the shape of another run of the same jobs behind them. */
export function RunRows({ jobs, before, big, machines = {} }: { jobs: Job[]; before?: Job[]; big?: JobId; machines?: Partial<Record<JobId, number>> }) {
  const text = useText().run;
  return (
    <ol className="rows" aria-label={text.rows}>
      {jobs.map((job, index) => {
        const was = before?.[index];
        const Glyph = jobIcons[job.id];
        const moved = was && (was.start !== job.start || was.end !== job.end);
        return (
          <Row
            key={job.id}
            icon={<Glyph />}
            name={text.jobs[job.id]}
            time={job.result === 'skipped' ? text.states.skipped : clock(job.end - job.start)}
            from={percent(job.free)}
            to={percent(job.end)}
            big={job.id === big}
            result={job.result}
            machines={machines[job.id]}
            under={moved && was.end > was.start && <span className="row-was" style={{ left: percent(was.start), width: percent(was.end - was.start) }} />}
          >
            <Parts parts={partsOf(job)} />
          </Row>
        );
      })}
    </ol>
  );
}

/** What each colour of a bar means, in words. */
export function Legend({ of = ['wait', 'ready', 'work', 'bad'] }: { of?: (Part['kind'] | 'was')[] }) {
  const text = useText().run;
  return (
    <ul className="legend" aria-label={text.legend}>
      {of.map((kind) => (
        <li key={kind}>
          <i className={kind} /> {text.parts[kind]}
        </li>
      ))}
    </ul>
  );
}

/** A sentence with its stressed words: the ones that stand between stars. */
export function Stressed({ text }: { text: string }) {
  return text.split('*').map((part, i) => (i % 2 ? <em key={i}>{part}</em> : part));
}
