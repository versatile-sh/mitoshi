import { useState } from 'react';
import { ArrowRight } from '@/components/icons';
import { Link } from '@/components/site-link';
import { ProductShot } from '@/components/product-shot';
import { CopyCommand, Screen, Segmented, StateIcon } from '@/components/ui';
import { button } from '@/lib/skin';
import { hero } from '@/lib/copy';
import { checks, clock, elapsedNow, jobMinutes, pullRequest, runTestsProgress } from '@/lib/sample';
import { docRoutes } from '../../src/nav';

type Way = 'install' | 'run';

const ways: { value: Way; label: string }[] = [
  { value: 'install', label: 'Install the CLI' },
  { value: 'run', label: 'Run a command' },
];

/** The first screen: the value in one headline, the install command with its copy button, the deploy choice and PR #42 with its last check advancing. */
export function Hero() {
  const [way, setWay] = useState<Way>('install');
  const command = way === 'install' ? hero.install : hero.run;
  const note = way === 'install' ? hero.installNote : hero.runNote;
  return (
    <section className="hero" aria-labelledby="hero-title">
      <div className="frame hero-grid">
        <div className="hero-copy">
          <h1 id="hero-title">{hero.title}</h1>
          <p className="lead">{hero.lead}</p>
          <div className="hero-actions">
            <Segmented label="What to copy" value={way} options={ways} onChange={setWay} />
            <CopyCommand command={command} label="Copy" />
            <p className="hero-note" aria-live="polite">
              {note}
            </p>
            <div className="hero-buttons">
              <Link className={button({ variant: 'secondary' })} to={docRoutes.deploy}>
                Deploy
                <ArrowRight aria-hidden="true" />
              </Link>
              <Link className={button({ variant: 'quiet' })} to={docRoutes.quickStart}>
                Quick start
              </Link>
            </div>
          </div>
        </div>
        <HeroScreen />
      </div>
      <div className="frame">
        <ProductShot id="overview" priority sizes="(min-width: 76rem) 1216px, 100vw" className="shot-after" />
      </div>
    </section>
  );
}

function HeroScreen() {
  const done = checks.filter((c) => c.state === 'passed').length;
  return (
    <figure className="hero-screen" aria-label={`Sample pull request ${pullRequest.number}: ${done} of ${checks.length} checks finished, Tests still running`}>
      <Screen title="Pull requests">
        <div className="pr-head">
          <p className="pr-title">
            <span className="pr-number">#{pullRequest.number}</span> {pullRequest.title}
          </p>
          <p className="pr-meta">
            {pullRequest.head} into {pullRequest.base} · opened by {pullRequest.author}
          </p>
        </div>
        <div className="pr-meter" role="img" aria-label={`${done} of ${checks.length} checks complete`}>
          {checks.map((c) => (
            <span key={c.id} className={`pr-segment pr-segment-${c.state}`} />
          ))}
        </div>
        <p className="pr-count">
          <strong>{done} of {checks.length}</strong> checks complete
        </p>
        <ul className="checks">
          {checks.map((c) => (
            <li key={c.id} className="check" data-state={c.state}>
              <StateIcon state={c.state} />
              <span className="check-name">{c.name}</span>
              <span className="check-time">{c.state === 'running' ? `${clock(c.seconds)} so far` : clock(c.seconds)}</span>
            </li>
          ))}
        </ul>
        <div className="hero-run">
          <div className="hero-run-head">
            <span>
              Run #{pullRequest.run} · Tests · shard 3
            </span>
            <span>
              Run tests · {runTestsProgress}% · ETA {clock(jobMinutes * 60 - elapsedNow)}
            </span>
          </div>
          <div className="progress" role="progressbar" aria-valuemin={0} aria-valuemax={100} aria-valuenow={runTestsProgress} aria-label="Run tests step progress">
            <span className="progress-fill" style={{ '--to': runTestsProgress / 100 } as React.CSSProperties} />
          </div>
        </div>
      </Screen>
    </figure>
  );
}
