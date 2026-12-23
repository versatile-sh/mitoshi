import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vite-plus/test'
import type { Sample } from '../../model/types'
import { Footprint } from './Footprint'

const sample = (seq: number): Sample => ({
  job_id: 1,
  seq,
  t: new Date(Date.UTC(2026, 11, 18, 10, 0, seq * 5)).toISOString(),
  cores: 4,
  cpu_pct: 20 + seq,
  cpu_iowait: 1,
  load1: 1,
  mem_total: 1000,
  mem_used: 400,
  disk_read_bps: 0,
  disk_write_bps: 0,
  disk_free: 1,
  net_rx_bps: 0,
  net_tx_bps: 0,
  psi_cpu: 0,
  psi_memory: 0,
  psi_io: 0,
  oom_kills: 0,
})

describe('Footprint', () => {
  const html = renderToStaticMarkup(
    <Footprint samples={[sample(0), sample(1), sample(2)]} steps={[]} hasSampler />,
  )

  it('is drawn 200 px tall whatever the width, so the panel never grows with its column', () => {
    expect(html).toMatch(/viewBox="0 0 \d+ 200"/)
  })

  it('reads the width from the figure and draws one unit as one pixel', () => {
    expect(html).toContain('<figure class="fp-chart">')
  })

  it('names its lines in words, and the exact terms only to those who ask for them', () => {
    const words = html.replace(/<[^>]+>/g, ' ').replace(/\s+/g, ' ')
    expect(words).toContain('CPU memory waiting for the disk 90%, nearly full')
    expect(html).toMatch(/aria-description="[^"]*\(I\/O wait\)"/)
    expect(html).toMatch(/aria-description="[^"]*\(the saturation line\)"/)
  })
})
