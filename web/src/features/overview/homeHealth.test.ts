import { describe, expect, it } from 'vite-plus/test'
import { homeHealth } from './FleetPanels'
import type { RepoCardData } from './types'

const card = (repo: string, over: Partial<RepoCardData> = {}): RepoCardData => ({
  repo,
  provider: 'github',
  default_branch: 'main',
  health: 'ok',
  running: 0,
  queued: 0,
  failed_24h: 0,
  success_rate_7d: null,
  p50_duration_s: null,
  p50_trend_pct: null,
  open_prs: 0,
  sparkline: [],
  ...over,
})

const ran: Partial<RepoCardData> = { sparkline: [{ run_id: 1, duration_s: 60, conclusion: 'success' }] }

describe('homeHealth', () => {
  it('caps the list at six', () => {
    const repos = Array.from({ length: 38 }, (_, i) => card(`o/r${i}`, ran))
    expect(homeHealth(repos)).toHaveLength(6)
  })

  it('puts failing first and never-run repositories last', () => {
    const out = homeHealth([card('o/empty'), card('o/ok', ran), card('o/bad', { ...ran, health: 'failing' })])
    expect(out.map((r) => r.repo)).toEqual(['o/bad', 'o/ok', 'o/empty'])
  })
})
