import { renderToStaticMarkup } from 'react-dom/server'
import { beforeEach, describe, expect, it, vi } from 'vite-plus/test'
import { NotMeasured, type NotMeasuredProps } from './NotMeasured'

const copy = vi.hoisted((): { text: (() => string) | undefined } => ({ text: undefined }))

vi.mock('../../ui', async (original) => ({
  ...(await original<typeof import('../../ui')>()),
  CopyButton: ({ text, label }: { text: () => string; label: string }) => {
    copy.text = text
    return <button type="button">{label}</button>
  },
}))

const drawn = (over: Partial<NotMeasuredProps> = {}): string =>
  renderToStaticMarkup(<NotMeasured repo="o/a" what={['CPU', 'memory', 'disk']} where="this run" {...over} />)

const words = (html: string): string => html.replace(/<[^>]*>/g, '').replace(/\s+/g, ' ')

beforeEach(() => {
  copy.text = undefined
})

describe('NotMeasured', () => {
  it('says in one line what is missing and what to do about it', () => {
    expect(words(drawn())).toContain(
      'CPU, memory and disk were not measured in this run. To see them next time, add two steps to the workflow',
    )
  })

  it('speaks of one figure as one', () => {
    expect(words(drawn({ what: ['CPU'], where: 'the latest runs' }))).toContain(
      'CPU was not measured in the latest runs. To see it next time, add two steps to the workflow',
    )
  })

  it('leads to the guide of the steps', () => {
    expect(drawn()).toMatch(/<a href="https:[^"]*action\/README\.md"[^>]*>add two steps/)
  })

  it('hands an AI agent the same task, with the repository and the missing figures', () => {
    drawn()
    expect(copy.text?.()).toContain('the repository o/a')
    expect(copy.text?.()).toContain('report CPU, memory, disk')
  })

  it('draws no empty figure', () => {
    expect(drawn()).not.toContain('class="stat')
  })
})
