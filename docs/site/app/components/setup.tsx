import { useEffect, useState } from 'react';
import { ArrowRight, ExternalLink } from 'lucide-react';
import { Link } from '@/components/site-link';
import { CopyCommand, SectionHead, Segmented } from '@/components/ui';
import { button } from '@/lib/skin';
import { setup } from '@/lib/copy';
import { repoBlob } from '@/lib/shared';
import { docRoutes } from '../../src/nav';

type Mode = 'local' | 'team';

const modes: { value: Mode; label: string }[] = [
  { value: 'local', label: 'On your machine' },
  { value: 'team', label: 'For a team' },
];

const fromHash = (): Mode | null => {
  const hash = typeof window === 'undefined' ? '' : window.location.hash;
  return hash === '#local' ? 'local' : hash === '#team' ? 'team' : null;
};

/** The local and team choice as one toggle that can be linked by hash, with the commands of each and the four ways to deploy a server. */
export function Setup() {
  const [mode, setMode] = useState<Mode>('local');
  useEffect(() => {
    const read = () => {
      const next = fromHash();
      if (next) setMode(next);
    };
    read();
    window.addEventListener('hashchange', read);
    return () => window.removeEventListener('hashchange', read);
  }, []);
  const choose = (next: Mode) => {
    setMode(next);
    window.history.replaceState(window.history.state, '', `#${next}`);
  };
  const { local, team } = setup;
  return (
    <section id="setup" className="section section-wash" aria-labelledby="setup-title">
      <div className="frame">
        <SectionHead id="setup-title" title={setup.title} lead={setup.lead} />
        <div className="setup">
          <Segmented label="Setup" value={mode} options={modes} onChange={choose} ids="setup" />
          <div className="setup-stage">
            <div role="tabpanel" id="setup-panel-local" aria-labelledby="setup-tab-local" className="setup-panel" data-active={mode === 'local' || undefined} inert={mode !== 'local'} aria-hidden={mode !== 'local'}>
              <h3>{local.title}</h3>
              <p>{local.text}</p>
              {local.commands.map((c) => (
                <CopyCommand key={c} command={c} />
              ))}
              <ul className="facts">
                {local.facts.map((f) => (
                  <li key={f}>{f}</li>
                ))}
              </ul>
              <Link className={button({ variant: 'secondary' })} to={docRoutes[local.cta.to]}>
                {local.cta.label}
                <ArrowRight aria-hidden="true" />
              </Link>
            </div>
            <div role="tabpanel" id="setup-panel-team" aria-labelledby="setup-tab-team" className="setup-panel" data-active={mode === 'team' || undefined} inert={mode !== 'team'} aria-hidden={mode !== 'team'}>
              <h3>{team.title}</h3>
              <p>{team.text}</p>
              <ul className="deploys">
                {team.options.map((o) => (
                  <li key={o.id}>
                    <Link to={`${docRoutes[o.to]}${o.hash}`} className="deploy">
                      <span className="deploy-name">
                        {o.name}
                        <ArrowRight aria-hidden="true" />
                      </span>
                      <span className="deploy-text">{o.text}</span>
                    </Link>
                  </li>
                ))}
              </ul>
              <p className="setup-needs">{team.needs}</p>
              <div className="setup-actions">
                <Link className={button({ variant: 'secondary' })} to={docRoutes[team.cta.to]}>
                  {team.cta.label}
                  <ArrowRight aria-hidden="true" />
                </Link>
                <a className={button({ variant: 'quiet' })} href={`${repoBlob}render.yaml`}>
                  Read render.yaml
                  <ExternalLink aria-hidden="true" />
                </a>
              </div>
            </div>
          </div>
        </div>
      </div>
    </section>
  );
}
