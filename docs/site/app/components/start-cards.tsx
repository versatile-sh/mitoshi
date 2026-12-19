import { ArrowRight } from '@/components/icons';
import { DownloadSimple, Gauge, Play, Robot, RocketLaunch, Terminal, type Icon } from '@/components/marks';
import { Link } from '@/components/site-link';
import { docRoutes } from '../../src/nav';

type Start = { to: string; title: string; text: string; mark: Icon };

const starts: readonly Start[] = [
  {
    to: docRoutes.quickStart,
    title: 'Install the CLI',
    mark: DownloadSimple,
    text: 'Build or install the binary, give it a token and open your repository runs on 127.0.0.1:7788.',
  },
  {
    to: docRoutes.localRuns,
    title: 'Run a command locally',
    mark: Terminal,
    text: 'Record any command or workflow job on your machine with mitoshi run and read it in the same portal.',
  },
  { to: '/#tour', title: 'Explore a live run', mark: Play, text: 'See parallel jobs, step timings and runner activity on a single timeline.' },
  {
    to: docRoutes.sampler,
    title: 'Add the sampler',
    mark: Gauge,
    text: 'Check permissions, add the start and stop steps and read CPU, memory and disk by step after the next run.',
  },
  {
    to: docRoutes.deploy,
    title: 'Deploy for a team',
    mark: RocketLaunch,
    text: 'Choose Docker Compose, Helm, systemd or the Render blueprint, then connect a repository.',
  },
  { to: '/#agent', title: 'Connect an MCP client', mark: Robot, text: 'Use the read-only MCP server to investigate workflow runs with your coding agent.' },
];

/** The six starting points of the docs home: each is a direct path to a result you can check. */
export function StartCards() {
  return (
    <ul className="start-cards not-prose">
      {starts.map(({ mark: Mark, ...s }) => (
        <li key={s.title}>
          <Link to={s.to} className="start-card">
            <span className="start-card-title">
              <span className="card-title">
                <Mark className="card-icon" />
                {s.title}
              </span>
              <ArrowRight aria-hidden="true" />
            </span>
            <span className="start-card-text">{s.text}</span>
          </Link>
        </li>
      ))}
    </ul>
  );
}
