import { CopyCommand } from '@/components/ui';
import { Link } from '@/components/site-link';
import { docRoutes } from '../../src/nav';
import { runUrl } from '../../src/run';

const answer = [
  ['title', '"Shard imbalance: slowest job is 2.16x the group mean"'],
  ['severity', '"high"'],
  ['rule', '"slowest job above 1.25x the mean of its matrix group and at least 30 s longer"'],
  ['evidence', '{ "jobs": 3, "max_s": 1829, "mean_s": 845.33, "ratio": 2.16 }'],
  ['savings', '{ "seconds": 983.67 }'],
  ['action', '"Rebalance the 3 sibling jobs so they finish together: the slowest ran 1829 s against a mean of 845 s. Split the work by measured duration, not by file count."'],
] as const;

/** What a coding agent asks and what it gets: the first finding of the run, shortened. */
export function Agent() {
  return (
    <section id="agent" className="agent" aria-labelledby="agent-title">
      <div className="words">
        <h2 id="agent-title">Your agent reads the same run.</h2>
        <p>
          The MCP server only reads. It gives an agent the finding, the numbers behind it and what to change, instead of a log to guess from. <Link to={docRoutes.agents}>Connect an agent</Link>.
        </p>
        <CopyCommand command="claude mcp add mitoshi -- mitoshi mcp" />
      </div>
      <div className="answer" role="group" aria-label="A question of an agent and the start of the answer">
        <p>Why did this run take 31 minutes?</p>
        <p>
          <b>analyze_run</b> {runUrl.replace('https://', '')}
        </p>
        <dl>
          {answer.map(([key, value]) => (
            <div key={key}>
              <dt>{key}</dt>
              <dd>{value}</dd>
            </div>
          ))}
        </dl>
      </div>
    </section>
  );
}
