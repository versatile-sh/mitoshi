import { CaretDown } from '@/components/icons';
import { Link } from '@/components/site-link';
import { docRoutes } from '../../src/nav';

const starts = [
  [docRoutes.quickStart, 'Install the CLI', 'Build or install the binary, give it a token and open your repository runs on 127.0.0.1:7788.'],
  [docRoutes.localRuns, 'Run a command locally', 'Record any command or workflow job on your machine with mitoshi run and read it in the same portal.'],
  ['/', 'Play a real run', 'Move through 28 jobs and 31 minutes of one of our own runs.'],
  [docRoutes.sampler, 'Add the sampler', 'Check permissions, add the start and stop steps and read CPU, memory and disk by step after the next run.'],
  [docRoutes.deploy, 'Deploy for a team', 'Choose Docker Compose, Helm, systemd or the Render blueprint, then connect a repository.'],
  [docRoutes.agents, 'Connect an MCP client', 'Use the read-only MCP server to investigate workflow runs with your coding agent.'],
] as const;

/** The six starting points of the docs home: each is a direct path to a result you can check. */
export function StartCards() {
  return (
    <ul className="start-rows not-prose">
      {starts.map(([to, title, text]) => (
        <li key={title}>
          <Link to={to} className="start-row">
            <strong>{title}</strong>
            <span>{text}</span>
            <CaretDown aria-hidden="true" />
          </Link>
        </li>
      ))}
    </ul>
  );
}
