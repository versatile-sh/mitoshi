import { renderToStaticMarkup } from 'react-dom/server'
import { Provider } from 'react-redux'
import { describe, expect, it, vi } from 'vite-plus/test'
import { createStore } from '../../app/store'
import type { RunView, Trend } from '../../model/types'
import { RunStats } from './RunStats'
import { job, view } from './testViews'

vi.stubGlobal('location', { pathname: '/', search: '' })

const drawn = (over: Partial<RunView>): string =>
  renderToStaticMarkup(
    <Provider store={createStore()}>
      <RunStats view={{ ...view([job({})], 'completed'), ...over }} />
    </Provider>,
  )

const tile = (id: string, over: Partial<RunView>): string =>
  new RegExp(`<section id="stat-${id}"[^]*?</section>`).exec(drawn(over))?.[0] ?? ''

const words = (html: string): string => html.replace(/<[^>]*>/g, ' ').replace(/\s+/g, ' ')

const trend = (over: Partial<Trend>): Trend => ({
  n: 10,
  p50_s: 600,
  p90_s: 700,
  delta_s: 0,
  delta_pct: 0,
  verdict: 'same',
  ...over,
})

const footprint = {
  samples: 9,
  cpu_avg: 38,
  cpu_p95: 95,
  mem_peak: 1024,
  mem_peak_pct: 40,
  iowait_avg: 0,
  psi_cpu_max: 0,
  psi_mem_max: 0,
  psi_io_max: 0,
}

const took = (over: Partial<Trend>): string => tile('wall', { trend: trend(over) })

describe('how long a run took', () => {
  describe('when earlier runs of its branch passed', () => {
    it('says what they took, and the difference only when there is a verdict', () => {
      expect(took({})).toContain('usually 10m\u00a000s')
      expect(took({ n: 1, verdict: 'unknown', delta_pct: 40 })).toContain('last time 10m\u00a000s')
      expect(took({ verdict: 'unknown', delta_pct: 40 })).not.toContain('stat-delta')
      expect(took({ verdict: 'worse', delta_pct: 40, delta_s: 60 })).toContain('stat-delta')
    })

    it('says beside its name how many runs that is', () => {
      expect(took({})).toContain('compared with the last 10 runs of its branch that passed')
      expect(took({ n: 1 })).toContain('compared with the one earlier run of its branch that passed')
    })

    it('leaves a faster run without a colour of its own', () => {
      const faster = took({ verdict: 'better', delta_pct: -40, delta_s: -60 })
      expect(faster).toContain('stat-delta')
      expect(faster).not.toMatch(/tone-(?:ok|warn|danger)/)
    })
  })

  describe('when no run of its branch passed before', () => {
    it('says so', () => {
      expect(took({ n: 0, verdict: 'unknown' })).toContain('no earlier run to compare with')
    })
  })

  describe('when only some of its jobs ran again', () => {
    it('says how many, and compares its duration with nothing', () => {
      const again = tile('wall', {
        jobs: [job({ id: 1 }), job({ id: 2, kept: true }), job({ id: 3, kept: true })],
      })
      expect(again).toContain('1 of 3 jobs ran again')
      expect(again).toContain('its duration is not compared with that of whole runs')
      expect(again).not.toContain('no earlier run')
    })
  })

  describe('while the run is going', () => {
    it('says that the figure still grows', () => {
      expect(tile('wall', view([job({})]))).toContain('so far')
    })
  })
})

const atOnce = (runner_s: number, wall_s: number): string => {
  const { analysis } = view([job({})], 'completed')
  const totals = { ...analysis.totals, runner_s, wall_s }
  return words(tile('runner', { analysis: { ...analysis, totals } }))
}

const waited = (queue_s: number): string =>
  tile('queue', { jobs: [job({ started_at: '2026-12-18T00:00:09Z', queue_s })] })

const billed = (billed_min: Record<string, number>, attempt = 1, earlier_usd?: number): string => {
  const { analysis, run } = view([job({})], 'completed')
  const totals = { ...analysis.totals, billed_min, ...(earlier_usd === undefined ? {} : { earlier_usd }) }
  return words(tile('cost', { run: { ...run, attempt }, analysis: { ...analysis, totals } }))
}

describe('the figures of a run beside its duration', () => {
  it('say how many jobs ran at a time, not how many there are', () => {
    expect(atOnce(420, 100)).toContain('4.2 jobs at a time ')
    expect(atOnce(104, 100)).toMatch(/1 job at a time $/)
    expect(atOnce(12, 100)).toContain('less than one job at a time')
    expect(atOnce(0, 100)).toContain('no job ran')
  })

  it('count one billed minute as one', () => {
    expect(billed({ linux: 1 })).toContain('1 billed minute ')
    expect(billed({ linux: 1, macos: 30 })).toContain('31 billed minutes')
    expect(billed({})).toContain('no billed minutes')
  })

  it('say what the attempts before this one cost, where that is known', () => {
    expect(billed({ linux: 2 }, 2, 0.168)).toMatch(/2 billed minutes, attempt.1 cost \$0\.17/)
    expect(billed({ linux: 2 }, 3, 0.168)).toContain('2 billed minutes, earlier attempts cost $0.17')
    expect(billed({ linux: 2 }, 2)).not.toContain('attempt')
  })

  it('warn about a wait of a minute and are never red or green, which mean failed and passed', () => {
    expect(waited(59)).toContain('tone-neutral')
    expect(waited(59)).not.toMatch(/tone-(?:ok|danger)/)
    expect(waited(60)).toContain('tone-warn')
    expect(words(waited(60))).toContain('longest wait 1m 00s')
  })
})

const busy = (id: string, over = {}): string =>
  words(tile(id, { jobs: [job({ footprint: { ...footprint, ...over } })] }))

describe('how busy the machines were', () => {
  it('says the level at its busiest first, then the average', () => {
    expect(busy('cpu')).toMatch(/CPU .*95 ?% at its busiest, 38% on average/)
    expect(busy('memory')).toContain('at its fullest, 40% of the machine')
  })

  it('says what the work waited for in words, and when it waited for nothing', () => {
    expect(busy('pressure', { psi_mem_max: 30 })).toContain('of the time, work waited for memory')
    expect(busy('pressure')).toContain('no work had to wait')
  })

  it('says nothing about machines when no job ran', () => {
    expect(drawn({ jobs: [] })).not.toContain('not-measured')
    expect(drawn({ jobs: [job({ started_at: '2026-12-18T00:00:09Z' })] })).toContain('not-measured')
  })

  it('has the same room under every figure, with or without a level', () => {
    expect(drawn({})).not.toContain('class="spark')
  })
})
