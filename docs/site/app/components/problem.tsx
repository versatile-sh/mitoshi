import { useCallback, useRef, useState } from 'react';
import { CaretDown } from '@/components/icons';
import { ProductShot } from '@/components/product-shot';
import { Screen, SectionHead, StateIcon } from '@/components/ui';
import { problem } from '@/lib/copy';
import { checks, clock, elapsedNow, jobMinutes, pullRequest, shards } from '@/lib/sample';
import { useOnceInView } from '@/lib/use-in-view';

const ticks = [0, 2, 4, 6, 8];

/** Three checks passed and one is running: selecting the open check opens its four lanes in place, with the pull request still in view. */
export function Problem() {
  const [open, setOpen] = useState(false);
  const touched = useRef(false);
  const seen = useCallback(() => {
    if (!touched.current) setOpen(true);
  }, []);
  const ref = useOnceInView<HTMLDivElement>(seen);
  const toggle = () => {
    touched.current = true;
    setOpen((v) => !v);
  };
  const done = checks.filter((c) => c.state === 'passed').length;
  const now = (elapsedNow / (jobMinutes * 60)) * 100;
  return (
    <section id="problem" className="section" aria-labelledby="problem-title">
      <div className="frame">
        <SectionHead id="problem-title" title={problem.title} lead={problem.lead} />
        <div className="problem" ref={ref}>
          <Screen title={`Pull request #${pullRequest.number} · ${pullRequest.title}`}>
            <p className="pr-count">
              <strong>
                {done} of {checks.length}
              </strong>{' '}
              checks complete
            </p>
            <ul className="checks">
              {checks.map((c) =>
                c.state === 'running' ? (
                  <li key={c.id} className="check check-open" data-state="running">
                    <button type="button" className="check-button" aria-expanded={open} aria-controls="problem-lanes" onClick={toggle}>
                      <StateIcon state="running" />
                      <span className="check-name">{c.name}</span>
                      <span className="check-time">{clock(c.seconds)} so far</span>
                      <span className="check-action">
                        {open ? 'Close' : 'Open Tests'}
                        <CaretDown aria-hidden="true" className="chevron" data-open={open || undefined} />
                      </span>
                    </button>
                  </li>
                ) : (
                  <li key={c.id} className="check" data-state={c.state}>
                    <StateIcon state={c.state} />
                    <span className="check-name">{c.name}</span>
                    <span className="check-time">{clock(c.seconds)}</span>
                  </li>
                ),
              )}
            </ul>
            <div id="problem-lanes" className="lanes" data-open={open || undefined} role="region" aria-label="Lanes of the Tests job">
              <p className="lanes-hint">Select Tests to open its four shards.</p>
              <div className="lanes-body" aria-hidden={!open}>
                <div className="lanes-summary">
                  <span>
                    <span className="key key-passed" aria-hidden="true" /> Finished 3
                  </span>
                  <span>
                    <span className="key key-running" aria-hidden="true" /> Running 1
                  </span>
                </div>
                <ol className="lane-list">
                  {shards.map((s) => {
                    const running = s.id === 3;
                    return (
                      <li key={s.id} className="lane">
                        <span className="lane-name">Shard {s.id}</span>
                        <span className="lane-track">
                          {running ? (
                            <>
                              <span className="lane-bar lane-bar-running" style={{ '--w': now / 100 } as React.CSSProperties} />
                              <span className="lane-bar lane-bar-expected" style={{ '--from': now / 100, '--w': 1 - now / 100 } as React.CSSProperties} />
                              <span className="lane-now" style={{ '--at': now / 100 } as React.CSSProperties} />
                            </>
                          ) : (
                            <span className="lane-bar lane-bar-done" style={{ '--w': s.minutes / jobMinutes } as React.CSSProperties} />
                          )}
                        </span>
                        <span className="lane-state">{running ? `Running · ${clock(elapsedNow)}` : `Finished · ${clock(s.minutes * 60)}`}</span>
                      </li>
                    );
                  })}
                </ol>
                <div className="lane-axis" aria-hidden="true">
                  {ticks.map((t) => (
                    <span key={t}>{t} min</span>
                  ))}
                </div>
              </div>
            </div>
          </Screen>
          <aside className="problem-note">
            <p>Shards 1, 2 and 4 finished at 4 minutes. Shard 3 has been running for {clock(elapsedNow)} and is still on its last step.</p>
            <p>The run ends when the slowest shard does, so the other three lanes cannot move it.</p>
          </aside>
        </div>
        <ProductShot id="shards" sizes="(min-width: 76rem) 1216px, 100vw" className="shot-after" />
      </div>
    </section>
  );
}
