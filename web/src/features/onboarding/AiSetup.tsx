import { CodeBlock, Icon } from '../../ui'
import { AI_SETUP_PROMPT } from './snippets'

/** Optional path above the checklist: one prompt that makes the user's coding agent do the setup. */
export const AiSetup = () => (
  <details className="su-ai">
    <summary className="su-ai-head">
      <Icon name="terminal" size={16} />
      <span className="su-ai-title">Let your coding agent do it</span>
      <Icon name="chevron-down" size={14} />
    </summary>
    <p className="su-text">
      Paste this into Claude Code, Codex or Cursor. It goes through the same steps with you and asks before it
      changes anything.
    </p>
    <CodeBlock code={AI_SETUP_PROMPT} label="AI setup prompt" />
  </details>
)
