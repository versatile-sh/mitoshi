import { ArrowRight } from '@/components/icons';
import { BellRinging, ChartLine, TreeStructure, type Icon } from '@/components/marks';
import { Link } from '@/components/site-link';
import { GrafanaPanel } from '@/components/grafana-panel';
import { SectionHead } from '@/components/ui';
import { button } from '@/lib/skin';
import { stack } from '@/lib/stack';
import { docRoutes } from '../../src/nav';

const marks: Record<(typeof stack.facts)[number]['title'], Icon> = { Prometheus: ChartLine, OTLP: TreeStructure, 'Incident tools': BellRinging };

/** The export to the observability stack the team already runs: a drawn Grafana dashboard with the series behind it, and the three ways out. */
export function Stack() {
  return (
    <section id="stack" className="section" aria-labelledby="stack-title">
      <div className="frame">
        <SectionHead id="stack-title" title={stack.title} lead={stack.lead} />
        <div className="stack">
          <figure className="stack-figure">
            <GrafanaPanel />
            <figcaption className="stack-series">
              <span>Series</span>
              {stack.series.map((name) => (
                <code key={name}>{name}</code>
              ))}
            </figcaption>
          </figure>
          <div className="stack-side">
            <ul className="stack-facts">
              {stack.facts.map((fact) => {
                const Mark = marks[fact.title];
                return (
                  <li key={fact.title}>
                    <h3 className="card-title">
                      <Mark className="card-icon" />
                      {fact.title}
                    </h3>
                    <p>{fact.text}</p>
                  </li>
                );
              })}
            </ul>
            <p className="stack-note">{stack.note}</p>
            <Link className={button({ variant: 'secondary' })} to={docRoutes.config}>
              {stack.link}
              <ArrowRight aria-hidden="true" />
            </Link>
          </div>
        </div>
      </div>
    </section>
  );
}
