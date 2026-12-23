import { LiveRun } from '@/components/live-run';
import { Stressed } from '@/components/run-rows';
import { Link } from '@/components/site-link';
import { CopyLine } from '@/components/ui';
import { installCommand, released } from '@/lib/shared';
import { button } from '@/lib/skin';
import { useText } from '@/lib/text';
import { docRoutes } from '../../src/nav';
import { aloneFor, aloneFrom, browserTests, clock } from '../../src/run';

/** The two ways in: follow your own runs, or host it for a team. */
export function StartLinks() {
  const text = useText().hero;
  return (
    <div className="start-links">
      <Link className={button()} to={docRoutes.quickStart}>
        {text.start}
      </Link>
      <Link className={button({ variant: 'secondary' })} to={docRoutes.deploy}>
        {text.deploy}
      </Link>
    </div>
  );
}

/** What Mitoshi is good for, the two ways in, and a run that shows it: why it was slow and why it failed. */
export function Hero() {
  const text = useText().hero;
  return (
    <section className="hero" aria-labelledby="hero-title">
      <div className="hero-words">
        <h1 id="hero-title">{text.title}</h1>
        <div>
          <p className="lead">{text.lead}</p>
          <StartLinks />
          <CopyLine command={installCommand} label={text.copy} />
          <p className="hero-note">{released ? text.platforms : `${text.platforms} ${text.builds}`}</p>
        </div>
      </div>
      <LiveRun>
        <p>
          <strong>
            <Stressed text={text.slow(clock(aloneFor))} />
          </strong>{' '}
          {text.rest(clock(aloneFrom))}
        </p>
        <p>
          <strong>
            <Stressed text={text.failed(browserTests.broken, browserTests.all)} />
          </strong>{' '}
          {text.broke}
        </p>
      </LiveRun>
    </section>
  );
}
