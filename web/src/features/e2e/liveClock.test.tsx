import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it, vi } from 'vite-plus/test'
import { ConfigProvider } from '../../app/config'
import { useLiveClock } from './liveClock'

vi.mock('../../lib/now', async (original) => ({
  ...(await original<typeof import('../../lib/now')>()),
  useNow: (tick: number | null) => tick ?? 0,
}))

const Tick = ({ over }: { over: boolean }) => useLiveClock(over)

const tickOf = (mode: 'server' | 'demo', over: boolean): string =>
  renderToStaticMarkup(
    <ConfigProvider value={{ mode, repos: ['o/r'] }}>
      <Tick over={over} />
    </ConfigProvider>,
  )

describe('useLiveClock', () => {
  it('goes on when the run ends, by the minute', () => {
    expect(tickOf('server', false)).toBe('1000')
    expect(tickOf('server', true)).toBe('60000')
  })

  it('stands still for the sample run', () => {
    expect(tickOf('demo', false)).toBe('0')
    expect(tickOf('demo', true)).toBe('0')
  })
})
