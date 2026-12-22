import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it, vi } from 'vite-plus/test'
import { ActionNote, ConfirmView } from './ActionDialog'

const noop = (): void => undefined

const view = (over: Partial<Parameters<typeof ConfirmView>[0]> = {}): string =>
  renderToStaticMarkup(
    <ConfirmView confirm="Merge" busy={false} error={null} onConfirm={noop} onCancel={noop} {...over}>
      <p>Merge it?</p>
    </ConfirmView>,
  )

describe('ConfirmView', () => {
  it('asks with a way out and a confirm button', () => {
    const out = view()
    expect(out).toContain('Merge it?')
    expect(out).toContain('Cancel')
    expect(out).toMatch(/<button[^>]*type="submit"[^>]*>[^]*Merge/)
    expect(out).not.toContain('role="alert"')
  })

  it('names the way out where Cancel would be read as the action', () => {
    expect(view({ confirm: 'Cancel run', keep: 'Keep it running' })).toContain('Keep it running')
  })

  it('disables confirm while sending and says so', () => {
    const out = view({ busy: true })
    expect(out).toMatch(/<button[^>]*disabled=""[^>]*type="submit"|<button[^>]*type="submit"[^>]*disabled=""/)
    expect(out).toContain('Sending')
  })

  it('shows the error inline so the person can retry', () => {
    expect(view({ error: 'Merge blocked' })).toMatch(/role="alert"[^>]*>Merge blocked/)
  })

  it('disables confirm when the form is invalid', () => {
    expect(view({ disabled: true })).toMatch(/disabled=""/)
  })

  it('calls nothing on render', () => {
    const onConfirm = vi.fn()
    view({ onConfirm })
    expect(onConfirm).not.toHaveBeenCalled()
  })
})

describe('ActionNote', () => {
  it('shows nothing without a status', () => {
    expect(renderToStaticMarkup(<ActionNote status={null} onDismiss={noop} />)).toBe('')
  })

  it('shows success and the demo note as information and an error as danger', () => {
    const done = renderToStaticMarkup(
      <ActionNote status={{ kind: 'done', message: 'Merged #7.' }} onDismiss={noop} />,
    )
    expect(done).toContain('tone-info')
    expect(done).toContain('Merged #7.')
    const demo = renderToStaticMarkup(
      <ActionNote status={{ kind: 'demo', message: 'Demo: not sent.' }} onDismiss={noop} />,
    )
    expect(demo).toContain('Demo: not sent.')
    const bad = renderToStaticMarkup(
      <ActionNote status={{ kind: 'error', message: 'Merge blocked' }} onDismiss={noop} />,
    )
    expect(bad).toContain('tone-danger')
  })
})
