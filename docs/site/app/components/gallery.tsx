import { useState } from 'react';
import { ArrowRight } from '@/components/icons';
import { BellRinging, Bug, ChartLine, FlowArrow, Lightbulb, Terminal, type Icon } from '@/components/marks';
import { Link } from '@/components/site-link';
import { ProductShot } from '@/components/product-shot';
import { Segmented, SectionHead } from '@/components/ui';
import { button } from '@/lib/skin';
import { gallery } from '@/lib/shots';
import { useStageHeight } from '@/lib/use-stage-height';
import type { ShotId } from '@/lib/shot-files';
import { docRoutes } from '../../src/nav';

const marks: Record<(typeof gallery.stops)[number]['id'], Icon> = { insights: Lightbulb, pipeline: FlowArrow, failures: Bug, trends: ChartLine, logs: Terminal, alerting: BellRinging };

const options = gallery.stops.map((stop) => ({ value: stop.id, label: stop.label }));

/** Six real captures of the portal, one frame: each tab answers one question and shows the screen that answers it. */
export function Gallery() {
  const [current, setCurrent] = useState<ShotId>(gallery.stops[0].id);
  const stage = useStageHeight<HTMLDivElement>(current);
  return (
    <section id="see-it" className="section" aria-labelledby="see-it-title">
      <div className="frame">
        <SectionHead id="see-it-title" title={gallery.title} lead={gallery.lead} />
        <div className="gallery">
          <Segmented label="Portal screens" value={current} options={options} onChange={setCurrent} ids="gallery" />
          <div ref={stage} className="gallery-stage">
            {gallery.stops.map((stop) => {
              const on = stop.id === current;
              const Mark = marks[stop.id];
              return (
                <div key={stop.id} id={`gallery-panel-${stop.id}`} role="tabpanel" aria-labelledby={`gallery-tab-${stop.id}`} className="gallery-panel" data-active={on || undefined} inert={!on} aria-hidden={!on}>
                  <div className="gallery-copy">
                    <h3 className="card-title">
                      <Mark className="card-icon" />
                      {stop.question}
                    </h3>
                    <p>{stop.text}</p>
                    <Link className={button({ variant: 'quiet', size: 'sm' })} to={docRoutes[stop.link.to]}>
                      {stop.link.label}
                      <ArrowRight aria-hidden="true" />
                    </Link>
                  </div>
                  <ProductShot id={stop.id} idle={!on} caption={false} sizes="(min-width: 64rem) 60vw, 100vw" className="gallery-shot" />
                </div>
              );
            })}
          </div>
        </div>
      </div>
    </section>
  );
}
