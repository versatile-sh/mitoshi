import { LiveRun } from '@/components/live-run';
import { CopyCommand } from '@/components/ui';
import { aloneFor, clock } from '../../src/run';
import { installCommand, released } from '@/lib/shared';

/** What Mitoshi is, the one command, and one real run of our own that shows it. */
export function Hero() {
  return (
    <section className="hero" aria-labelledby="hero-title">
      <div className="hero-say">
        <div className="hero-words">
          <h1 id="hero-title">See what your pipeline is doing.</h1>
          <p className="lead">
            An open source dashboard for GitHub Actions, on your own machine or server. See where the time goes, what broke and what to change first.
          </p>
        </div>
        <div className="hero-start">
          <CopyCommand command={installCommand} />
          <p>
            {released ? 'For Linux and macOS. ' : 'For Linux and macOS. Until the first release it builds with Go and leaves out the browser dashboard. '}
            <a href="#start">{released ? 'Then open the dashboard' : 'Build the dashboard'}</a>
          </p>
        </div>
      </div>
      <LiveRun>
        <p>
          <strong>One shard ran alone for {clock(aloneFor)}.</strong> It took 2.16 times the average of its group, hit its 30 minute limit and took two checks down with it.
        </p>
      </LiveRun>
    </section>
  );
}
