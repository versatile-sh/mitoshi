import { ArrowRight } from '@/components/icons';
import { Sparkle, Terminal } from '@/components/marks';
import { Link } from '@/components/site-link';
import { CopyCommand } from '@/components/ui';
import { docRoutes } from '../../src/nav';

/** A failed test, the evidence behind the diagnosis and the MCP registration command. */
export function Agent() {
  return (
    <section className="frame feature reverse" id="agent">
      <div className="feature-copy">
        <p className="eyebrow">AI &amp; MCP</p>
        <h2>Ask why the build failed.</h2>
        <p>
          Turn on the optional AI assistant to investigate a failure with the job log in view. Or give your coding agent read-only access to runs and findings
          over MCP.
        </p>
        <Link className="text-link" to={docRoutes.agents}>
          Connect an MCP client <ArrowRight />
        </Link>
      </div>
      <div className="diagnosis panel">
        <h3>
          <Sparkle /> AI diagnosis <span>Run #183</span>
        </h3>
        <div className="evidence">
          <code>FAIL &nbsp; TestRefreshToken</code>
          <samp>auth_test.go:87 · expected 200, got 401</samp>
          <p>The request reached the server, but the server rejected the token. Check whether the test fixture expires before the refresh call.</p>
        </div>
        <div className="terminal">
          <p>
            <Terminal /> Claude Code
          </p>
          <CopyCommand command="claude mcp add mitoshi -- mitoshi mcp" />
        </div>
      </div>
    </section>
  );
}
