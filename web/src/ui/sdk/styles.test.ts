import { createRequire } from 'node:module'
import { dirname, join } from 'node:path'
import { pathToFileURL } from 'node:url'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vite-plus/test'
import { adoptOverlayStyles } from './styles'

const core = dirname(createRequire(import.meta.url).resolve('@ui-sdk/core'))

const writes: string[] = []

class Sheet {
  public css = ''
  public replaceSync(css: string): void {
    this.css = css
    writes.push(css)
  }
}

const page = () => {
  const doc = {
    adoptedStyleSheets: [] as Sheet[],
    defaultView: { CSSStyleSheet: Sheet },
    head: { querySelector: () => ({ nonce: '', getAttribute: () => '' }) },
    getElementById: () => null,
  }
  return doc
}

const callable = (value: unknown): value is (...args: unknown[]) => unknown => typeof value === 'function'

const ofTheSdk = async (file: string, name: string): Promise<(...args: unknown[]) => unknown> => {
  const code: object = await import(/* @vite-ignore */ pathToFileURL(join(core, file)).href)
  const found: unknown = Reflect.get(code, name)
  if (!callable(found)) throw new Error(`${file} has no ${name}`)
  return found
}

describe('the rules of the overlays', () => {
  beforeEach(() => {
    writes.length = 0
    vi.stubGlobal('CSSStyleSheet', Sheet)
    vi.stubGlobal('document', page())
  })
  afterEach(() => {
    vi.unstubAllGlobals()
    for (const key of ['ui-sdk.styles@1', 'ui-sdk.popover-reset@2'])
      Reflect.deleteProperty(globalThis, Symbol.for(key))
  })

  it('are not written again when the SDK opens its first overlay', async () => {
    const [reset, hidden] = await Promise.all([
      ofTheSdk('foundation/popups/popup.js', 'resetPopoverStyles'),
      ofTheSdk('foundation/platform/style.js', 'enforceHidden'),
    ])
    adoptOverlayStyles()
    const atStart = [...writes]
    for (const name of ['popover', 'dialog', 'drawer'])
      for (const part of ['content', 'backdrop']) reset(document, [`[data-slot="${name}-${part}"]`])
    hidden(document)
    expect(atStart).not.toEqual([])
    expect(writes).toEqual(atStart)
    expect(document.adoptedStyleSheets).toHaveLength(atStart.length)
  })

  it('are written by the SDK for an overlay that nobody named here', async () => {
    const reset = await ofTheSdk('foundation/popups/popup.js', 'resetPopoverStyles')
    adoptOverlayStyles()
    reset(document, ['[data-slot="tray-content"]'])
    expect(writes.at(-1)).toContain('[data-slot="tray-content"][popover]')
    expect(writes.at(-1)).toContain('[data-slot="popover-content"][popover]')
  })
})
