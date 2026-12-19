import { useState, type ReactNode } from 'react';
import { ArrowLeft, ArrowRight } from '@/components/icons';
import { FlowArrow, Gauge, Lightbulb, Pulse, Stethoscope, type Icon } from '@/components/marks';
import { SectionHead } from '@/components/ui';
import { LiveScreen } from '@/components/screens/live';
import { CanvasScreen } from '@/components/screens/canvas';
import { ResourcesScreen } from '@/components/screens/resources';
import { DiagnosisScreen } from '@/components/screens/diagnosis';
import { FindingsScreen } from '@/components/screens/findings';
import { button } from '@/lib/skin';
import { tour } from '@/lib/copy';
import { useStageHeight } from '@/lib/use-stage-height';

const marks: Record<(typeof tour.blocks)[number]['id'], Icon> = { live: Pulse, canvas: FlowArrow, runner: Gauge, evidence: Stethoscope, ideal: Lightbulb };

const screens: Record<(typeof tour.blocks)[number]['id'], ReactNode> = {
  live: <LiveScreen />,
  canvas: <CanvasScreen />,
  runner: <ResourcesScreen />,
  evidence: <DiagnosisScreen />,
  ideal: <FindingsScreen />,
};

/** One interactive frame with five stops, the six feature blocks beside them, previous and next buttons, and a static view that shows every screen. */
export function Tour() {
  const [index, setIndex] = useState(0);
  const [all, setAll] = useState(false);
  const blocks = tour.blocks;
  const stage = useStageHeight<HTMLDivElement>(blocks[index]!.id, !all);
  const last = blocks.length - 1;
  const select = (next: number) => {
    setIndex(next);
    const tab = document.getElementById(`tour-tab-${blocks[next]!.id}`);
    const list = tab?.parentElement;
    if (tab && list) list.scrollTo({ left: tab.offsetLeft - (list.clientWidth - tab.offsetWidth) / 2 });
  };
  const go = (next: number) => select(Math.min(last, Math.max(0, next)));
  function keys(event: React.KeyboardEvent, i: number) {
    const next = event.key === 'ArrowDown' || event.key === 'ArrowRight' ? (i === last ? 0 : i + 1) : event.key === 'ArrowUp' || event.key === 'ArrowLeft' ? (i === 0 ? last : i - 1) : event.key === 'Home' ? 0 : event.key === 'End' ? last : -1;
    if (next < 0) return;
    event.preventDefault();
    select(next);
    document.getElementById(`tour-tab-${blocks[next]!.id}`)?.focus();
  }
  return (
    <section id="tour" className="section section-tour" aria-labelledby="tour-title">
      <div className="frame">
        <SectionHead id="tour-title" title={tour.title} lead={tour.lead} />
        <div className="tour">
          <div className="tour-side">
            <div className="tour-list" role="tablist" aria-label="Product tour stops">
              {blocks.map((b, i) => {
                const Mark = marks[b.id];
                return (
                  <button
                    key={b.id}
                    type="button"
                    role="tab"
                    id={`tour-tab-${b.id}`}
                    aria-controls={`tour-panel-${b.id}`}
                    aria-selected={i === index}
                    tabIndex={i === index ? 0 : -1}
                    className="tour-item"
                    onClick={() => select(i)}
                    onKeyDown={(event) => keys(event, i)}
                  >
                    <Mark className="card-icon" />
                    <span className="tour-item-short" aria-hidden="true">
                      {b.short}
                    </span>
                    <span className="tour-item-title">{b.title}</span>
                    <span className="tour-item-text">{b.text}</span>
                  </button>
                );
              })}
            </div>
            <div className="tour-captions" aria-hidden="true">
              {blocks.map((b, i) => (
                <p key={b.id} className="tour-caption" data-active={i === index || undefined}>
                  <strong>{b.title}.</strong> {b.text}
                </p>
              ))}
            </div>
            <a className="tour-agent" href="#agent">
              <span className="tour-item-title">
                {tour.agent.title}
                <ArrowRight aria-hidden="true" />
              </span>
              <span className="tour-item-text">{tour.agent.text}</span>
            </a>
          </div>
          <div className="tour-main">
            <div ref={stage} className="tour-stage" data-all={all || undefined}>
              {blocks.map((b, i) => {
                const on = all || i === index;
                return (
                  <div key={b.id} id={`tour-panel-${b.id}`} role="tabpanel" aria-labelledby={`tour-tab-${b.id}`} className="tour-panel" data-active={on || undefined} inert={!on} aria-hidden={!on}>
                    {screens[b.id]}
                  </div>
                );
              })}
            </div>
            <div className="tour-controls">
              <button type="button" className={button({ variant: 'secondary', size: 'sm' })} onClick={() => go(index - 1)} disabled={all || index === 0}>
                <ArrowLeft aria-hidden="true" />
                Previous
              </button>
              <span className="tour-count" aria-live="polite">
                {all ? 'All screens' : `${index + 1} of ${blocks.length} · ${blocks[index]!.short}`}
              </span>
              <button type="button" className={button({ variant: 'secondary', size: 'sm' })} onClick={() => go(index + 1)} disabled={all || index === last}>
                Next
                <ArrowRight aria-hidden="true" />
              </button>
              <button type="button" className={button({ variant: 'quiet', size: 'sm' })} aria-pressed={all} onClick={() => setAll((v) => !v)}>
                {all ? 'Step through' : 'Show all screens'}
              </button>
            </div>
          </div>
        </div>
      </div>
    </section>
  );
}
