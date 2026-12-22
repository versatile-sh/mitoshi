import { useEffect, useId, useState, type KeyboardEvent } from 'react';
import { shotFiles, shotPath, shotSrcSet, shotWidths, type ShotId, type Theme } from '@/lib/shot-files';

type Stop = { id: ShotId; tab: string; title: string; body: string };

const stops: Stop[] = [
  { id: 'fleet', tab: 'Fleet', title: 'Every repository at a glance', body: 'Runs, failure rate, duration and queue wait across the fleet, each with its trend and the change from the previous period.' },
  { id: 'pipeline', tab: 'Run timeline', title: 'Where the wall time went', body: 'Every job on one timeline, with queue time, the critical path and each step coloured by what it does.' },
  { id: 'insights', tab: 'Insights', title: 'Findings ranked by time saved', body: 'Unbalanced shards, slow steps and saturated runners, each with its evidence and the time it costs.' },
  { id: 'failures', tab: 'Failures', title: 'Why it broke, in one place', body: 'Failed jobs grouped by cause, with the log line that broke.' },
  { id: 'tests', tab: 'Browser tests', title: 'What the browser showed when a test failed', body: 'The error, the line of code, the steps, the screenshots and the video of a failed Playwright or Cypress test, inside its run.' },
  { id: 'pr', tab: 'Pull request', title: 'Can it merge, and what did CI cost?', body: 'The merge verdict, every check, wall time and runner cost against main, with the workflows first.' },
  { id: 'files', tab: 'Files changed', title: 'Review the diff beside its CI', body: 'A file tree next to the diff, with syntax highlighting and the size of every change.' },
  { id: 'workflows', tab: 'Workflows', title: 'Every workflow of a repository', body: 'Runs, success rate and duration per workflow, with the slowest and the flakiest on top.' },
  { id: 'flaky', tab: 'Flaky tests', title: 'Tests that pass and fail on the same code', body: 'Flaky tests ranked by how often they flip, with the runs where they did.' },
  { id: 'overview', tab: 'Repository', title: 'One repository, the whole picture', body: 'Recent runs with their findings, what needs attention and the slowest workflows, on one page.' },
  { id: 'trends', tab: 'Trends', title: 'Is CI getting slower?', body: 'Duration, failure rate, queue wait and cost over time, compared with the period before.' },
  { id: 'cost', tab: 'Cost', title: 'What CI costs, and who spends it', body: 'Estimated spend by repository, runner class and workflow, at your own rates.' },
  { id: 'queue', tab: 'Queue', title: 'Waiting for a runner', body: 'Queue wait by runner label and repository, so you can see which pool is short.' },
  { id: 'logs', tab: 'Logs', title: 'Search every job log', body: 'One search across the logs of every run, with the step and the line it came from.' },
  { id: 'alerting', tab: 'Alerting', title: 'Hear about it first', body: 'Rules on duration, failures and cost, delivered to Slack or a webhook.' },
  { id: 'access', tab: 'Access', title: 'Who can see and do what', body: 'Roles per workspace, single sign-on and an audit trail of every change.' },
];

const themes: Theme[] = ['dark', 'light'];

function Shot({ id, title, first }: { id: ShotId; title: string; first: boolean }) {
  const file = shotFiles[id];
  const widths = shotWidths(id);
  return (
    <>
      {themes.map((theme) => (
        <picture key={theme} className={`tour-shot tour-shot-${theme}`}>
          <source type="image/avif" srcSet={shotSrcSet(id, theme, 'avif')} sizes="(min-width: 75rem) 72rem, 100vw" />
          <source type="image/webp" srcSet={shotSrcSet(id, theme, 'webp')} sizes="(min-width: 75rem) 72rem, 100vw" />
          <img
            src={shotPath(id, theme, widths[1] ?? file.width, 'webp')}
            width={file.width}
            height={file.height}
            alt={`Mitoshi panel: ${title.toLowerCase()}`}
            loading={first ? 'eager' : 'lazy'}
            fetchPriority={first ? 'high' : 'low'}
            decoding="async"
          />
        </picture>
      ))}
    </>
  );
}

/** Turns true once the page has loaded and the browser is idle, or as soon as the returned function is called. */
function useSettled(): [boolean, () => void] {
  const [settled, setSettled] = useState(false);
  const settle = () => setSettled(true);
  useEffect(() => {
    const idle = window.requestIdleCallback ?? ((run: () => void) => window.setTimeout(run, 200));
    const whenIdle = () => void idle(() => setSettled(true), { timeout: 2000 });
    if (document.readyState === 'complete') whenIdle();
    else window.addEventListener('load', whenIdle, { once: true });
    return () => window.removeEventListener('load', whenIdle);
  }, []);
  return [settled, settle];
}

/** A tabbed tour of the panel with real screens from the demo data, in the visitor's theme; the views behind the first load after the page. */
export function Tour() {
  const [at, setAt] = useState(0);
  const [settled, settle] = useSettled();
  const base = useId();
  const stop = stops[at] ?? stops[0]!;
  const move = (event: KeyboardEvent<HTMLDivElement>) => {
    const step = event.key === 'ArrowRight' ? 1 : event.key === 'ArrowLeft' ? -1 : 0;
    if (!step) return;
    event.preventDefault();
    const next = (at + step + stops.length) % stops.length;
    setAt(next);
    document.getElementById(`${base}-tab-${next}`)?.focus();
  };
  return (
    <section className="frame tour" id="panel" aria-labelledby="tour-title">
      <div className="tour-heading">
        <p className="eyebrow">The panel</p>
        <h2 id="tour-title">See it before you install it</h2>
        <p>Real screens from the demo data. Pick a view.</p>
      </div>
      <div className="tour-tabs" role="tablist" aria-label="Panel views" onKeyDown={move} onPointerEnter={settle} onFocus={settle}>
        {stops.map((s, i) => (
          <button
            key={s.id}
            id={`${base}-tab-${i}`}
            type="button"
            role="tab"
            aria-selected={i === at}
            aria-controls={`${base}-panel`}
            tabIndex={i === at ? 0 : -1}
            className="tour-tab"
            onClick={() => setAt(i)}
          >
            {s.tab}
          </button>
        ))}
      </div>
      <div className="tour-stage" id={`${base}-panel`} role="tabpanel" aria-labelledby={`${base}-tab-${at}`}>
        <div className="tour-caption">
          <h3>{stop.title}</h3>
          <p>{stop.body}</p>
        </div>
        <div className="tour-window">
          <div className="tour-bar" aria-hidden="true">
            <span />
            <span />
            <span />
          </div>
          <div className="tour-screens">
            {stops.map((s, i) => (
              <div key={s.id} className="tour-screen" data-active={i === at || undefined} aria-hidden={i !== at} inert={i !== at}>
                {settled || i === at || i === 0 ? <Shot id={s.id} title={s.title} first={i === 0} /> : null}
              </div>
            ))}
          </div>
        </div>
      </div>
    </section>
  );
}
