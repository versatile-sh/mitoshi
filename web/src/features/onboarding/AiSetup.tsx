import { CodeBlock, Icon } from '../../ui'
import { AI_SETUP_PROMPT } from './snippets'

/** Optional path above the checklist: one prompt that makes the user's coding agent do the setup. */
export const AiSetup = () => (
  <details className="su-ai">
    <summary className="su-ai-head">
      <Icon name="terminal" size={16} />
      <span className="su-ai-title">Set up with your AI agent</span>
      <Icon name="chevron-down" size={14} />
    </summary>
    <p className="su-text">
      Paste this prompt into Claude Code, Codex or Cursor to connect a repository and verify the sampler.
    </p>
    <CodeBlock code={AI_SETUP_PROMPT} label="AI setup prompt" />
  </details>
)
