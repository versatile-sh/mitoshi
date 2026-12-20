import { renderToStaticMarkup } from 'react-dom/server'
import { beforeEach, describe, expect, it, vi } from 'vite-plus/test'

const copy = vi.hoisted(() => ({ text: undefined as (() => string) | undefined }))

vi.mock('../../ui', async (original) => ({
  ...(await original<typeof import('../../ui')>()),
  CopyButton: (props: { text: () => string }) => {
    copy.text = props.text
    return <button type="button">Copy for AI</button>
  },
}))

import { PrStats } from './PrStats'
import type { StatCell } from './derive'

const cell = (key: StatCell['key'], label: string, group: StatCell['group'], quiet: boolean, value: string): StatCell => ({
  key,
  label,
  value: quiet ? '–' : value,
  detail: null,
  hint: label,
  group,
  quiet,
})

const cells = (over: Partial<Record<StatCell['key'], boolean>> = {}): StatCell[] => [
  cell('wall', 'Wall time', 'time', over.wall ?? false, '19m 40s'),
  cell('queue', 'Queue', 'time', over.queue ?? false, '57m 30s'),
  cell('runner', 'Runner time', 'time', over.runner ?? false, '2h 01m'),
  cell('billed', 'Billed', 'time', over.billed ?? false, '210 min'),
  cell('cpu', 'CPU', 'resource', over.cpu ?? false, '54%'),
  cell('memory', 'Memory peak', 'resource', over.memory ?? false, '2.0 GB'),
  cell('disk', 'Disk I/O', 'resource', over.disk ?? false, '1.0 MB read'),
]

const sampling = { cpu: true, memory: true, disk: true }

const html = (list: StatCell[]): string => renderToStaticMarkup(<PrStats cells={list} delta={null} repo="o/r" />)

beforeEach(() => {
  copy.text = undefined
})

describe('PrStats', () => {
  describe('with every measurement present', () => {
    it('shows each value and no telemetry card', () => {
      const out = html(cells())
      expect(out).toContain('19m 40s')
      expect(out).toContain('2.0 GB')
      expect(out).not.toContain('Telemetry unavailable')
      expect(out).not.toContain('aria-hidden')
    })
  })

  describe('without the sampler', () => {
    const out = html(cells(sampling))

    it('keeps the real values readable in their own cells', () => {
      const real = out.slice(0, out.indexOf('pr-stats-locked'))
      for (const value of ['19m 40s', '57m 30s', '2h 01m', '210 min']) expect(real).toContain(value)
      expect(real).not.toContain('aria-hidden')
    })

    it('renders every missing field as a placeholder in a layer hidden from assistive technology', () => {
      const ghost = out.slice(out.indexOf('pr-stats-ghost'), out.indexOf('pr-stats-lock"'))
      expect(ghost).toContain('aria-hidden="true"')
      for (const label of ['CPU', 'Memory peak', 'Disk I/O']) expect(ghost).toContain(`>${label}<`)
      expect(ghost).toContain('00%')
    })

    it('names what is missing, how to fix it and offers the prompt for an AI agent', () => {
      expect(out).toContain('Telemetry unavailable')
      expect(out).toContain('CPU, Memory peak and Disk I/O')
      expect(out).toContain('Add the sampler step to collect resource usage.')
      expect(out).toContain('Copy for AI')
    })

    it('copies a prompt that names the repository and the missing measurements', () => {
      html(cells(sampling))
      expect(copy.text?.()).toContain('the repository o/r')
      expect(copy.text?.()).toContain('report CPU, Memory peak, Disk I/O')
    })
  })

  describe('with no summary at all', () => {
    it('dims the queue, runner and billed cells too and lists them', () => {
      const out = html(cells({ ...sampling, queue: true, runner: true, billed: true }))
      expect(out).toContain('Queue, Runner time, Billed, CPU, Memory peak and Disk I/O')
      expect(out).toContain('19m 40s')
    })
  })

  describe('with only time measurements missing', () => {
    it('says they appear later and offers no prompt', () => {
      const out = html(cells({ queue: true }))
      expect(out).toContain('Measurements appear after the latest runs are processed.')
      expect(out).not.toContain('Copy for AI')
    })
  })
})
