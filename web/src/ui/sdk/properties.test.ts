import { readFileSync, readdirSync } from 'node:fs'
import { createRequire } from 'node:module'
import { dirname, join } from 'node:path'
import { afterEach, describe, expect, it, vi } from 'vite-plus/test'
import { registerOverlayProperties } from './properties'

const core = dirname(createRequire(import.meta.url).resolve('@ui-sdk/core'))

const inOrder = (names: string[]): string[] => names.toSorted((a, b) => a.localeCompare(b))

const registering = (): string[] =>
  inOrder(
    readdirSync(core, { recursive: true, encoding: 'utf8' })
      .filter((file) => file.endsWith('.js') && !file.startsWith('testing'))
      .filter((file) =>
        /registerProperty|registerUninherited\(/.test(readFileSync(join(core, file), 'utf8')),
      ),
  )

describe('the css properties of the overlays', () => {
  afterEach(() => vi.unstubAllGlobals())

  it('are registered before the page has anything to style again', () => {
    const names: string[] = []
    vi.stubGlobal('CSS', { registerProperty: ({ name }: { name: string }) => void names.push(name) })
    registerOverlayProperties()
    const source = ['foundation/platform/position.js', 'foundation/popups/sheet-effects.js']
      .map((file) => readFileSync(join(core, file), 'utf8'))
      .join('\n')
    const wanted = [...source.matchAll(/^var (?:roomVariables|variables) = \[([^\]]*)\]/gm)].flatMap(
      ([, list = '']) => [...list.matchAll(/"(--[\w-]+)"/g)].map(([, name = '']) => name),
    )
    expect(inOrder(names)).toEqual(inOrder(wanted))
  })

  it('come from no other file of the SDK than the ones read here', () => {
    expect(registering()).toEqual([
      'components/scroll-area/scroll-area-view.js',
      'foundation/platform/position.js',
      'foundation/platform/style.js',
      'foundation/popups/sheet-effects.js',
    ])
  })

  it('are left alone by a browser that cannot register them', () => {
    vi.stubGlobal('CSS', {})
    expect(registerOverlayProperties).not.toThrow()
  })
})
