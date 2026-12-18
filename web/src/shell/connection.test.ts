import { describe, expect, it } from 'vite-plus/test'
import { outageOf } from './ConnectionBanner'

describe('outageOf', () => {
  it('never reports an outage in demo mode', () => {
    expect(outageOf('demo', 'retrying', true)).toBeNull()
    expect(outageOf('demo', 'static', false)).toBeNull()
  })
  it('reports reconnecting while the stream retries', () => {
    expect(outageOf('server', 'retrying', false)).toBe('reconnecting')
  })
  it('reports offline when the server cannot be reached', () => {
    expect(outageOf('server', 'live', true)).toBe('offline')
    expect(outageOf('local', 'retrying', true)).toBe('reconnecting')
  })
  it('treats a closed stream as a quiet state, not an outage', () => {
    expect(outageOf('local', 'static', false)).toBeNull()
  })
  it('stays silent while healthy', () => {
    expect(outageOf('server', 'live', false)).toBeNull()
    expect(outageOf('local', 'connecting', false)).toBeNull()
  })
})
