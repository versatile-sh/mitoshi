import { describe, expect, it } from 'vite-plus/test'
import parts from './parts.css?raw'

const sheets = import.meta.glob<string>('../**/*.css', { query: '?raw', import: 'default', eager: true })

describe('the columns of a frame', () => {
  it('are no business of what is in it, so opening a panel styles nothing under the frame again', () => {
    expect(parts).toMatch(/@property --frame-cols \{\s*syntax: '\*';\s*inherits: false;\s*\}/)
  })

  it('are read by the frame itself alone', () => {
    const readers = Object.values(sheets).flatMap((css) =>
      [...css.matchAll(/([^{}]+)\{[^{}]*var\(--frame-cols/g)].map((m) => (m[1] ?? '').trim()),
    )
    expect(readers).toEqual(['.page .panel-frame'])
  })
})
