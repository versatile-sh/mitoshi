import { describe, expect, it } from 'vite-plus/test'
import { renderToStaticMarkup } from 'react-dom/server'
import { lazyOverlay } from './lazy'

const Overlay = lazyOverlay<{ open: boolean }>(() =>
  Promise.resolve(({ open }) => <b>{open ? 'open' : 'closed'}</b>),
)

describe('lazyOverlay', () => {
  describe('when closed and not warm', () => {
    it('renders nothing', () => {
      expect(renderToStaticMarkup(<Overlay open={false} />)).toBe('')
    })
  })

  it('exposes a preload that fetches the chunk', () => {
    expect(typeof Overlay.preload).toBe('function')
  })
})
