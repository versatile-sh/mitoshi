import { isValidElement, type ReactNode } from 'react'
import { renderToStaticMarkup } from 'react-dom/server'
import { beforeEach, describe, expect, it, vi } from 'vite-plus/test'

const clip = vi.hoisted(() => ({ copied: false, copy: vi.fn(async (_text: string) => {}) }))

vi.mock('../lib/clipboard', () => ({ useClipboard: () => [clip.copied, clip.copy] }))

import { CodeBlock } from './CodeBlock'
import { CopyButton } from './CopyButton'

const html = (node: ReactNode): string => renderToStaticMarkup(node)

type ClickProps = { onClick?: () => void; children?: ReactNode }

const findClick = (node: ReactNode): (() => void) | undefined => {
  if (!isValidElement<ClickProps>(node)) return undefined
  if (typeof node.props.onClick === 'function') return node.props.onClick
  return [node.props.children].flat().map(findClick).find(Boolean)
}

beforeEach(() => {
  clip.copied = false
  clip.copy.mockClear()
})

describe('CodeBlock', () => {
  describe('with one line', () => {
    it('centres the button beside the code', () => {
      expect(html(<CodeBlock code="mitoshi version" label="version command" />)).toContain(
        'data-lines="single"',
      )
    })
  })

  describe('with several lines', () => {
    it('pins the button to the top and keeps the text verbatim', () => {
      const out = html(<CodeBlock code={'a\n  b'} label="steps" />)
      expect(out).toContain('data-lines="multi"')
      expect(out).toContain('a\n  b')
    })
  })

  it('names the scrollable code area and the button by its label', () => {
    const out = html(<CodeBlock code="x" label="serve command" />)
    expect(out).toContain('aria-label="serve command"')
    expect(out).toContain('tabindex="0"')
    expect(out).toContain('aria-label="Copy serve command"')
  })

  describe('when Copy is pressed', () => {
    it('writes the exact text', () => {
      const code = 'line 1\n  line 2 && "quoted"'
      findClick(CopyButton({ text: code, subject: 'steps' }))?.()
      expect(clip.copy).toHaveBeenCalledWith(code)
    })
  })

  describe('after a copy', () => {
    it('shows Copied and announces it politely', () => {
      clip.copied = true
      const out = html(<CodeBlock code="x" label="serve command" />)
      expect(out).toContain('Copied')
      expect(out).toMatch(/role="status" aria-live="polite">serve command copied</)
    })
  })
})
