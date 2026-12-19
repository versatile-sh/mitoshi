import { describe, expect, it } from 'vite-plus/test'
import { safeHref } from './safeHref'

describe('safeHref', () => {
  it.each(['https://github.com/o/r/actions/runs/1', 'http://localhost:8080/x'])('keeps %s', (url) => {
    expect(safeHref(url)).toBe(url)
  })

  it.each([
    'javascript:alert(1)',
    'data:text/html,<b>x</b>',
    'vbscript:x',
    '//evil.test/x',
    'not a url',
    '',
    null,
    undefined,
  ])('drops %s', (url) => {
    expect(safeHref(url)).toBeUndefined()
  })
})
