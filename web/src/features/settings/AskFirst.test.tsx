import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vite-plus/test'
import { AskFirst, AskRow, problemIn } from './AskFirst'
import { SheetForm } from './Sheet'

const reset = (changed: number) => (
  <AskRow
    id="reset-detectors"
    label="Every detector at once"
    help="Puts every number back."
    act="Reset to defaults"
    sure="Reset all"
    doing="Resetting"
    off={changed === 0}
    rest={changed === 0 ? 'They all are as they came.' : `${changed} changed`}
    onDo={() => Promise.resolve('')}
  />
)

const action = (
  <AskFirst
    label="Sign out"
    name="Sign ana out"
    sure="Sign out now"
    doing="Signing out"
    onDo={() => Promise.resolve('')}
  />
)

const button = (html: string): string => /<button[^>]*aria-label="Sign ana out"[^>]*>/.exec(html)?.[0] ?? ''

describe('an action that cannot be taken back', () => {
  it('shows one button at rest, and not yet the one that does it', () => {
    const html = renderToStaticMarkup(action)
    expect(button(html)).toMatch(/^<button(?!.*disabled)/)
    expect(html).not.toContain('Sign out now')
  })

  it('is off where nothing can be changed, with the reason', () => {
    const html = renderToStaticMarkup(<SheetForm locked="The demo is read only.">{action}</SheetForm>)
    expect(button(html)).toContain('disabled')
    expect(html).toContain('aria-description="The demo is read only."')
  })
})

describe('a setting that cannot be taken back', () => {
  it('says beside its button what is true now, before anybody asks', () => {
    const html = renderToStaticMarkup(reset(3))
    expect(html).toMatch(/<button(?![^>]*disabled)[^>]*><span class="btn-label">Reset to defaults/)
    expect(html).toContain('<span role="status">3 changed</span>')
    expect(html).not.toContain('Reset all')
  })

  it('is off with the reason when there is nothing to do', () => {
    const html = renderToStaticMarkup(reset(0))
    expect(html).toMatch(/<button[^>]*disabled=""/)
    expect(html).toContain('<span role="status">They all are as they came.</span>')
  })
})

describe('problemIn', () => {
  it.each([
    ['nothing after an answer', { data: null }, ''],
    [
      'the words of the server after a refusal',
      { error: { status: 409, data: { title: 'Conflict', detail: 'The token is gone.' } } },
      'The token is gone.',
    ],
  ])('says %s', (_, answer, text) => {
    expect(problemIn(answer, 'It was not done.')).toBe(text)
  })
})
