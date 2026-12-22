import { afterEach, describe, expect, it, vi } from 'vite-plus/test'
import { copyText } from './clipboard'

const kept: Promise<Blob>[] = []

const Item = vi.fn(function keep(data: Record<string, Promise<Blob>>) {
  kept.push(...Object.values(data))
})

const write = vi.fn(() => Promise.all(kept))
const writeText = vi.fn(() => Promise.resolve())

const browser = (over: Record<string, unknown> = {}) =>
  vi.stubGlobal('navigator', { clipboard: { write, writeText, ...over } })

const late = (): Promise<string> => new Promise((done) => setTimeout(done, 5, 'late'))

describe('copying a text', () => {
  afterEach(() => {
    vi.unstubAllGlobals()
    vi.clearAllMocks()
    kept.length = 0
  })

  it('hands over one that is still on its way at once, while the click still counts as permission', async () => {
    vi.stubGlobal('ClipboardItem', Item)
    browser()
    const done = copyText(late())
    expect(write).toHaveBeenCalledOnce()
    expect(await done).toBe(true)
    expect(await (await kept[0])?.text()).toBe('late')
  })

  it('waits for it in a browser that cannot take a promise', async () => {
    vi.stubGlobal('ClipboardItem', undefined)
    browser()
    expect(await copyText(late())).toBe(true)
    expect(writeText).toHaveBeenCalledWith('late')
  })

  it('is false when the text never comes or the browser refuses', async () => {
    vi.stubGlobal('ClipboardItem', undefined)
    browser()
    expect(await copyText(Promise.reject(new Error('gone')))).toBe(false)
    browser({ writeText: () => Promise.reject(new Error('refused')) })
    expect(await copyText('now')).toBe(false)
  })
})
