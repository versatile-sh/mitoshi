import { describe, expect, it, vi } from 'vite-plus/test'
import { renderToStaticMarkup } from 'react-dom/server'
import { lazyOverlay, lazyTrigger } from './lazy'

type BoxProps = { open: boolean }

const Box = ({ open }: BoxProps) => <b>{open ? 'open' : 'closed'}</b>

const box = (load = vi.fn(async () => Box)) => ({ load, Overlay: lazyOverlay<BoxProps>(load) })

describe('an overlay whose code comes late', () => {
  it('draws nothing and asks for nothing while nobody wants it', () => {
    const { load, Overlay } = box()
    expect(renderToStaticMarkup(<Overlay open={false} />)).toBe('')
    expect(load).not.toHaveBeenCalled()
  })

  it('draws nothing, not even a placeholder, before its code is here', () => {
    const { Overlay } = box()
    expect(Overlay.isWarm()).toBe(false)
    expect(renderToStaticMarkup(<Overlay open />)).toBe('')
  })

  it('is mounted closed once its code is here, so that its first open moves like any later one', async () => {
    const { Overlay } = box()
    await Overlay.warm()
    expect(Overlay.isWarm()).toBe(true)
    expect(renderToStaticMarkup(<Overlay open />)).toBe('<b>closed</b>')
  })

  it('stays out of the page while it is closed, also with its code here', async () => {
    const { Overlay } = box()
    await Overlay.warm()
    expect(renderToStaticMarkup(<Overlay open={false} />)).toBe('')
    expect(renderToStaticMarkup(<Overlay open={false} warm />)).toBe('<b>closed</b>')
  })

  it('brings its code once, and again only after a failure', async () => {
    const { load, Overlay } = box(vi.fn(async () => Box).mockRejectedValueOnce(new Error('gone')))
    await expect(Overlay.warm()).rejects.toThrow('gone')
    expect(Overlay.isWarm()).toBe(false)
    await Overlay.warm()
    await Overlay.warm()
    expect(load).toHaveBeenCalledTimes(2)
  })
})

const Still = () => <button type="button">still</button>

describe('a control whose code comes late', () => {
  it('shows its static trigger until a click, whether its code is here or not', async () => {
    const Control = lazyTrigger<object>(async () => () => <button type="button">real</button>, Still)
    expect(renderToStaticMarkup(<Control />)).toContain('still')
    await Control.warm()
    expect(Control.isWarm()).toBe(true)
    expect(renderToStaticMarkup(<Control />)).toContain('still')
  })
})
