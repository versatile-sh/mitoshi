import { ArrowRight, Check, Copy } from '@/components/icons';
import { ListChecks, PlugsConnected, PuzzlePiece } from '@/components/marks';
import { CopyCommand, Inline, SectionHead } from '@/components/ui';
import { button } from '@/lib/skin';
import { useCopy } from '@/lib/use-copy';
import { Link } from '@/components/site-link';
import { agent } from '@/lib/copy';
import { docRoutes } from '../../src/nav';

const prompt = agent.prompt.join('\n\n');

/** The agent setup: the full prompt in a readable box with one copy button, a manual path, what to check afterwards, and the skill and MCP lines. */
export function Agent() {
  const { state, copy } = useCopy(prompt);
  const copied = state === 'copied';
  return (
    <section id="agent" className="section section-wash" aria-labelledby="agent-title">
      <div className="frame">
        <SectionHead id="agent-title" title={agent.title} lead={agent.lead} />
        <div className="agent">
          <div className="prompt">
            <div className="prompt-bar">
              <span className="prompt-title">Setup prompt</span>
              <button type="button" className={`${button({ variant: 'primary', size: 'sm' })} copy-button`} onClick={copy} data-copied={copied || undefined}>
                <span className="idle">
                  <Copy aria-hidden="true" /> Copy setup prompt
                </span>
                <span className="done" aria-hidden="true">
                  <Check aria-hidden="true" /> Copied
                </span>
              </button>
              <span className="sr-only" role="status">
                {copied ? 'Copied' : state === 'failed' ? 'Copy failed: select the prompt and copy it by hand' : ''}
              </span>
            </div>
            <div className="prompt-body" tabIndex={0} role="region" aria-label="Setup prompt text">
              {agent.prompt.map((p) => (
                <p key={p}>{p}</p>
              ))}
            </div>
          </div>
          <div className="agent-side">
            <div>
              <h3 className="card-title">
                <PuzzlePiece className="card-icon" />
                Install the skill
              </h3>
              <p>The skill carries the same steps, so your agent can set up Mitoshi again later.</p>
              <CopyCommand command={agent.skillInstall} label="Copy" prompt={false} />
            </div>
            <div>
              <h3 className="card-title">
                <PlugsConnected className="card-icon" />
                Connect the MCP server
              </h3>
              <p>Read-only. Register it in the client that should read your runs.</p>
              <CopyCommand command="claude mcp add mitoshi -- mitoshi mcp" label="Copy" />
            </div>
            <div>
              <h3 className="card-title">
                <ListChecks className="card-icon" />
                What to check afterwards
              </h3>
              <ol className="check-list">
                {agent.checklist.map((c) => (
                  <li key={c}>
                    <Inline text={c} />
                  </li>
                ))}
              </ol>
            </div>
            <div className="agent-actions">
              <Link className={button({ variant: 'secondary' })} to={docRoutes.quickStart}>
                Set up manually
                <ArrowRight aria-hidden="true" />
              </Link>
              <Link className={button({ variant: 'quiet' })} to={docRoutes.mcp}>
                MCP tools
              </Link>
            </div>
          </div>
        </div>
      </div>
    </section>
  );
}
