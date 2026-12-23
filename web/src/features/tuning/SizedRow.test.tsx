import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vite-plus/test'
import type { SizedJob } from './runners'
import { SizedRow } from './SizedRow'

const measured: SizedJob = {
  repo: 'o/web-shop',
  workflow: 'ci',
  job: 'unit',
  runner: 'linux',
  runs: 12,
  machines: 1,
  runnerS: 5000,
  usage: {
    runs: 12,
    samples: 900,
    cores: 4,
    memTotal: 16_000_000_000,
    memPeak: 9_000_000_000,
    cpuAvgPct: 80,
    cpuP95Pct: 100,
    cpuHotPct: 61,
    memPeakPct: 56,
  },
  verdict: 'larger',
  class: 'linux-8-cores',
  needCores: 8,
  needMemGb: 12,
  durationS: 430,
  afterS: 280,
  costMicros: 30_000,
  afterCostMicros: 45_000,
  bestCase: true,
  monthCostMicros: -6_750_000,
}

const cells = (more: Partial<SizedJob> = {}): Record<string, string> => {
  const html = renderToStaticMarkup(
    <table>
      <tbody>
        <SizedRow j={{ ...measured, ...more }} />
      </tbody>
    </table>,
  )
  return Object.fromEntries(
    [...html.matchAll(/<td([^>]*)>(.*?)<\/td>/g)].flatMap(([, attributes = '', body = '']) => {
      const said = (name: string) => new RegExp(`${name}="([^"]*)"`).exec(attributes)?.[1]
      const text = body
        .replaceAll(/<svg[^>]*aria-label="([^"]*)"[^>]*>/g, ' $1 ')
        .replaceAll(/<[^>]*>/g, ' ')
        .replaceAll(/\s+/g, ' ')
        .trim()
      const label = said('data-label')
      return label ? [[label, [text, ...(text ? [said('data-unit') ?? ''] : [])].join(' ').trim()]] : []
    }),
  )
}

describe('a job of the runner sizes', () => {
  it('names both runners and what the move changes when another one fits better', () => {
    expect(cells()).toEqual({
      Runner: 'linux better linux-8-cores',
      CPU: '100% CPU',
      Memory: '56% memory',
      Fit: 'CPU full',
      Time: '7m 10s today',
      After: '4m 40s after',
      '30 days': '$6.75 more in 30 days',
    })
  })

  it('says nothing of a move when the runner is right', () => {
    const { Runner, After, Time, '30 days': bill } = cells({ verdict: 'right', class: '', afterS: 430 })
    expect({ Runner, After, Time, bill }).toEqual({ Runner: 'linux', After: '', Time: '7m 10s', bill: '' })
  })

  it('says that the effect is not known for a runner without a list of sizes', () => {
    const { Runner, After, '30 days': bill } = cells({ class: '', monthCostMicros: null })
    expect(Runner).toBe('linux better More cores')
    expect([After, bill]).toEqual(['not known after', 'not known in 30 days'])
  })

  it('leaves the shares empty for a job that was not measured', () => {
    const { CPU, Memory, Fit } = cells({ usage: null, verdict: 'no_samples', class: '' })
    expect({ CPU, Memory, Fit }).toEqual({ CPU: '', Memory: '', Fit: 'Not measured' })
  })
})
