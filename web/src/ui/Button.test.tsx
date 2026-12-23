import type { ReactElement } from 'react'
import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it, vi } from 'vite-plus/test'
import { Button, type ButtonProps } from './Button'

const markup = (props: ButtonProps): string => renderToStaticMarkup(<Button {...props} />)

const drawn = (props: ButtonProps): ReactElement<{ onClick: (e: { preventDefault: () => void }) => void }> =>
  Button(props)

describe('Button', () => {
  describe('while what it started goes on', () => {
    const busy: ButtonProps = { type: 'submit', children: 'Save', busy: true, busyLabel: 'Saving' }

    it('is not switched off, so that it keeps the focus, and says that it is at work', () => {
      const html = markup(busy)
      expect(html).not.toMatch(/ disabled/)
      expect(html).toContain('aria-busy="true"')
      expect(html).toContain('aria-disabled="true"')
    })

    it('does nothing when it is pressed again, and sends no form', () => {
      const onClick = vi.fn()
      const preventDefault = vi.fn()
      drawn({ ...busy, onClick }).props.onClick({ preventDefault })
      expect(onClick).not.toHaveBeenCalled()
      expect(preventDefault).toHaveBeenCalledOnce()
    })

    it('holds the room of both of its words, at rest too, so that nothing beside it moves', () => {
      const words = '<span>Save</span><span>Saving</span>'
      expect(markup(busy)).toContain(words)
      expect(markup({ ...busy, busy: false })).toContain(words)
    })
  })

  it('says nothing of a wait at rest', () => {
    expect(markup({ children: 'Save' })).not.toMatch(/aria-(busy|disabled)/)
  })
})
