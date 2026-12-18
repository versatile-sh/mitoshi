import { ArrowRight } from 'lucide-react';
import { Link } from '@/components/site-link';
import { docRoutes } from '../../src/nav';

const starts = [
  { to: docRoutes.quickStart, title: 'Install the CLI', text: 'Build or install the binary, give it a token and open your repository runs on 127.0.0.1:7788.' },
  { to: docRoutes.localRuns, title: 'Run a command locally', text: 'Record any command or workflow job on your machine with mitoshi run and read it in the same portal.' },
  { to: '/#tour', title: 'Explore a sample run', text: 'Follow one pull request, labelled Sample data, from its last open check to the failing test.' },
  { to: docRoutes.sampler, title: 'Add the sampler', text: 'Check permissions, add the start and stop steps and read CPU, memory and disk by step after the next run.' },
  { to: docRoutes.deploy, title: 'Deploy for a team', text: 'Choose Docker Compose, Helm, systemd or the Render blueprint, then connect a repository.' },
  { to: '/#agent', title: 'Copy the setup prompt', text: 'Read the instructions first, then let your coding agent install Mitoshi and wire your workflow.' },
] as const;

/** The six starting points of the docs home: each is a direct path to a result you can check. */
export function StartCards() {
  return (
    <ul className="start-cards not-prose">
      {starts.map((s) => (
        <li key={s.title}>
          <Link to={s.to} className="start-card">
            <span className="start-card-title">
              {s.title}
              <ArrowRight aria-hidden="true" />
            </span>
            <span className="start-card-text">{s.text}</span>
          </Link>
        </li>
      ))}
    </ul>
  );
}
