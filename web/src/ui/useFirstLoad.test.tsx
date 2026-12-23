import { useState } from 'react'
import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vite-plus/test'
import { useFirstLoad } from './useFirstLoad'

type Seen = { isLoading: boolean; data?: string }

const Page = ({ seen }: { seen: readonly Seen[] }) => {
  const [n, setN] = useState(0)
  const now = seen[n]
  const waits = useFirstLoad(Boolean(now?.isLoading), now?.data !== undefined)
  if (n < seen.length - 1) setN(n + 1)
  return waits ? 'waits' : (now?.data ?? 'none')
}

const after = (...seen: Seen[]): string => renderToStaticMarkup(<Page seen={seen} />)

const asked: Seen = { isLoading: true }
const failed: Seen = { isLoading: false }
const read: Seen = { isLoading: false, data: 'rows' }

describe('useFirstLoad', () => {
  it('waits until the first answer', () => {
    expect(after(asked)).toBe('waits')
    expect(after(asked, read)).toBe('rows')
  })
  it('keeps what is there while it is read again', () => {
    expect(after(asked, read, { isLoading: true, data: 'rows' })).toBe('rows')
  })
  it('waits again after a failure, and after a choice that nothing is known of, instead of saying that there is nothing', () => {
    expect(after(asked, failed, asked)).toBe('waits')
    expect(after(asked, read, asked)).toBe('waits')
  })
})
