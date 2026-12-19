import { renderToStaticMarkup } from 'react-dom/server'
import { Provider } from 'react-redux'
import { describe, expect, it, vi } from 'vite-plus/test'
import { createStore } from '../../app/store'
import type { Footprint } from '../../model/types'
import { JobDetail } from './JobDetail'
import { job, view } from './testViews'

vi.mock('../../app/route', async (original) => ({
  ...(await original<typeof import('../../app/route')>()),
  useHash: () => '',
}))

vi.stubGlobal('location', { hash: '' })

const footprint: Footprint = {
  samples: 30,
  cpu_avg: 61,
  cpu_p95: 90,
  mem_peak: 2_147_483_648,
  mem_peak_pct: 40,
  iowait_avg: 1,
  psi_cpu_max: 0,
  psi_mem_max: 0,
  psi_io_max: 0,
}

const render = (over: Parameters<typeof job>[0]): string => {
  const j = job({ id: 5, name: 'lighthouse-site', ...over })
  return renderToStaticMarkup(
    <Provider store={createStore()}>
      <JobDetail view={view([j])} job={j} drift={0} onClose={() => {}} />
    </Provider>,
  )
}

describe('JobDetail', () => {
  describe('on a job the sampler did not measure', () => {
    const html = render({})

    it('says so in one line with a link to the sampler docs instead of empty CPU and memory cells', () => {
      expect(html).toContain('CPU and memory are not measured for this job')
      expect(html).toContain('href="https://github.com/versatile-sh/mitoshi/blob/main/action/README.md"')
      expect(html).not.toContain('CPU avg')
      expect(html).not.toContain('Memory peak')
    })

    it('keeps wall and queue time', () => {
      expect(html).toContain('<dt>Wall</dt>')
      expect(html).toContain('<dt>Queued</dt>')
    })
  })

  describe('on a job the sampler measured', () => {
    const html = render({ footprint })

    it('shows the CPU and memory cells and no sampler note', () => {
      expect(html).toContain('<dt>CPU avg</dt>')
      expect(html).toContain('<dt>Memory peak</dt>')
      expect(html).not.toContain('not measured for this job')
    })
  })

  describe('the controls', () => {
    const html = render({})

    it('are one row holding the Steps and Findings switch and the links to Logs and Diagnosis', () => {
      const bar = /<div class="detail-bar">([\s\S]*?)<\/div><\/div>/.exec(html)?.[1] ?? ''
      expect(bar).toContain('Job detail view')
      expect(bar).toContain('>Logs<')
      expect(bar).toContain('>Diagnosis<')
    })
  })
})
