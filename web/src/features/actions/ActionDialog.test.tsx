import type { ReactNode } from 'react'
import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it, vi } from 'vite-plus/test'
import { ActionDialog, ConfirmView } from './ActionDialog'
import type { ActionStatus } from './types'

vi.mock('../../ui', async (original) => ({
  ...(await original<typeof import('../../ui')>()),
  Dialog: ({ title, children }: { title: string; children: ReactNode }) => (
    <section>
      <h2>{title}</h2>
      {children}
    </section>
  ),
}))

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

describe('ActionDialog', () => {
  const asked = (status: ActionStatus | null): string =>
    renderToStaticMarkup(
      <ActionDialog
        open
        title="Cancel this run?"
        confirm="Cancel run"
        busy={false}
        status={status}
        onConfirm={noop}
        onCancel={noop}
      >
        <p>It stops now.</p>
      </ActionDialog>,
    )

  it('asks while nothing was sent', () => {
    expect(asked(null)).toContain('<h2>Cancel this run?</h2>')
    expect(asked(null)).toContain('It stops now.')
  })

  it('has what GitHub said in the place of the question, and only a way to close it', () => {
    const html = asked({ kind: 'done', message: 'GitHub cancels ci #7.' })
    expect(html).toContain('<h2>Sent to GitHub</h2>')
    expect(html).toMatch(/role="status"[^>]*>GitHub cancels ci #7\./)
    expect(html).not.toContain('It stops now.')
    expect(html).not.toContain('type="submit"')
    expect(html).toContain('Close')
  })

  it('says in the demo that nothing was sent', () => {
    expect(asked({ kind: 'demo', message: 'This is the demo.' })).toContain('<h2>Not sent</h2>')
  })

  it('keeps the question over an error, so that it can be sent again', () => {
    const html = asked({ kind: 'error', message: 'This run is too old.' })
    expect(html).toContain('<h2>Cancel this run?</h2>')
    expect(html).toMatch(/role="alert"[^>]*>This run is too old\./)
    expect(html).toContain('type="submit"')
  })
})
