import { CodeBlock, Icon } from '../../ui'
import { AI_SETUP_PROMPT } from './snippets'

/** Optional path above the checklist: one prompt that makes the user's coding agent do the setup. */
export const AiSetup = () => (
  <section className="su-ai" aria-labelledby="su-ai-title">
    <div className="su-ai-head">
      <Icon name="terminal" size={16} />
      <h3 id="su-ai-title" className="su-ai-title">
        Set up with your AI agent
      </h3>
    </div>
    <p className="su-text">
      Paste this into Claude Code, Codex or Cursor in your repository. The agent installs Mitoshi, asks which
      repositories to follow, adds the sampler through a pull request, connects the MCP server and checks it
      with a real run. Prefer to do it yourself? The steps below are the same path by hand.
    </p>
    <CodeBlock code={AI_SETUP_PROMPT} label="AI setup prompt" />
  </section>
)
