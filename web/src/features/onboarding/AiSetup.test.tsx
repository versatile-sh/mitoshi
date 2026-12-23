import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vite-plus/test'
import { AiSetup } from './AiSetup'
import { AI_SETUP_PROMPT, MCP_COMMAND } from './snippets'

describe('AiSetup', () => {
  it('renders the prompt in a code block named for it', () => {
    const out = renderToStaticMarkup(<AiSetup />)
    expect(out).toContain('Let your coding agent do it')
    expect(out).toContain('aria-label="AI setup prompt"')
    expect(out).toContain('data-lines="multi"')
  })

  describe('the prompt', () => {
    it('uses the install, MCP and verify commands the product has', () => {
      expect(AI_SETUP_PROMPT).toContain('curl -fsSL https://mitoshi.versatile.sh/install | sh')
      expect(AI_SETUP_PROMPT).toContain(MCP_COMMAND)
      expect(AI_SETUP_PROMPT).toContain('mitoshi analyze <run-url> --format md')
      expect(AI_SETUP_PROMPT).toContain('mitoshi serve --repo owner/name --open')
    })
  })
})
