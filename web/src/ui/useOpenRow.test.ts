import { describe, expect, it, vi } from 'vite-plus/test'
import { showOpenRow } from './useOpenRow'

const listWith = ({ focus = false, open = true }: { focus?: boolean; open?: boolean }) => {
  const scrollIntoView = vi.fn()
  return {
    scrollIntoView,
    contains: () => focus,
    querySelector: (selector: string) => (open && selector === '.is-open' ? { scrollIntoView } : null),
  }
}

describe('showOpenRow', () => {
  it('brings the row that a link opened into sight, and no further', () => {
    const list = listWith({})
    showOpenRow(list, null, false)
    expect(list.scrollIntoView).toHaveBeenCalledWith({ block: 'nearest' })
  })

  it('leaves the list alone after a press in it', () => {
    const list = listWith({ focus: true })
    showOpenRow(list, null, false)
    expect(list.scrollIntoView).not.toHaveBeenCalled()
  })

  it('leaves the list where the reader left it on the way back', () => {
    const list = listWith({})
    showOpenRow(list, null, true)
    expect(list.scrollIntoView).not.toHaveBeenCalled()
  })

  it('does nothing while no row is open', () => {
    expect(() => showOpenRow(listWith({ open: false }), null, false)).not.toThrow()
  })
})
