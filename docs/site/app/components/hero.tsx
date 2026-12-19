import { ArrowRight } from '@/components/icons';
import { GitHubMark } from '@/components/logo';
import { Link } from '@/components/site-link';
import { LiveRun } from '@/components/screens/live';
import { button } from '@/lib/skin';
import { repoUrl } from '@/lib/shared';
import { docRoutes } from '../../src/nav';

/** The two installation paths shared by the introduction and the closing section. */
export function StartLinks() {
  return (
    <div className="start-links">
      <Link className={button()} to={docRoutes.quickStart}>
        Quick start <ArrowRight />
      </Link>
      <Link className={button({ variant: 'secondary' })} to={docRoutes.deploy}>
        Deploy for a team
      </Link>
    </div>
  );
}

/** A family of signal traces behind the run. */
export function Signal() {
  return (
    <svg className="signal" viewBox="0 0 1440 600" preserveAspectRatio="none" aria-hidden="true" fill="none" stroke="currentColor">
      {Array.from({ length: 28 }, (_, i) => (
        <path key={i} d={`M-10 ${470 + i * 6} C360 ${660 - i * 6} 510 ${590 - i * 9} 785 ${380 + i * 6} S1210 ${100 + i * 16} 1450 ${40 + i * 8}`} />
      ))}
    </svg>
  );
}

/** The problem and the live workflow side by side. */
export function Hero() {
  return (
    <section className="hero" aria-labelledby="hero-title">
      <Signal />
      <div className="frame hero-grid">
        <div>
          <a href={repoUrl} className="open-source">
            <GitHubMark /> Open source on GitHub
          </a>
          <h1 id="hero-title">
            See inside <span>GitHub <em>Actions.</em></span>
          </h1>
          <p className="lead">What’s holding up your pull request? Mitoshi shows live runs, slow steps, and the log lines behind failed checks.</p>
          <StartLinks />
        </div>
        <LiveRun />
      </div>
    </section>
  );
}
