import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vite-plus/test'
import { AskFirst, problemIn } from './AskFirst'
import { SheetForm } from './Sheet'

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
