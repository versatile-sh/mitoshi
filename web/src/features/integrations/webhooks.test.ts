import { describe, expect, it } from 'vite-plus/test'
import { hookHint, readHookResult, readWebhooks, resultLine, type RepoHook } from './webhooks'

const base: RepoHook = {
  repo: 'o/r',
  status: 'healthy',
  lastDelivery: null,
  accepted: 0,
  rejected: 0,
  mismatches: 0,
  lastMismatchAt: null,
  pollIntervalS: 600,
}

describe('readWebhooks', () => {
  it('reads the health rows and falls back on unknown values', () => {
    const doc = readWebhooks({
      configured: true,
      can_manage: true,
      callback_url: 'https://m.example/api/webhook',
      totals: { accepted: 3, rejected: 1, signature_mismatches: 2 },
      repos: [
        {
          repo: 'o/r',
          status: 'healthy',
          last_delivery: '2026-12-19T10:00:00Z',
          accepted: 3,
          poll_interval_s: 600,
        },
        { repo: 'o/q', status: 'weird' },
        7,
      ],
    })
    expect(doc?.canManage).toBe(true)
    expect(doc?.totals).toEqual({ accepted: 3, rejected: 1, mismatches: 2 })
    expect(doc?.repos.map((r) => r.status)).toEqual(['healthy', 'none'])
    expect(doc?.repos[0]?.pollIntervalS).toBe(600)
  })

  it('refuses a body that is not a health document', () => {
    expect(readWebhooks({ repos: 'x' })).toBeNull()
    expect(readWebhooks(null)).toBeNull()
  })
})

describe('hookHint', () => {
  const now = Date.parse('2026-12-19T10:10:00Z')

  it('names the safety poll of a healthy repository', () => {
    const hint = hookHint({ ...base, lastDelivery: '2026-12-19T10:00:00Z', accepted: 4 }, now)
    expect(hint).toContain('last delivery 10 min ago')
    expect(hint).toContain('4 accepted')
    expect(hint).toContain('safety polling every 10 min')
  })

  it('shows mismatches and the resumed polling of a silent repository', () => {
    const hint = hookHint({ ...base, status: 'misconfigured', mismatches: 2, pollIntervalS: 3 }, now)
    expect(hint).toContain('no delivery seen')
    expect(hint).toContain('2 signature mismatches')
    expect(hint).toContain('polling every 3 s')
    expect(hint).not.toContain('safety')
  })
})

describe('resultLine', () => {
  it('reports what the verification found', () => {
    const r = readHookResult({
      scope: 'o/r',
      action: 'created',
      hook_id: 9,
      ping_sent: true,
      report: { found: true, active: false, missing_events: ['push'], last_status_code: 401 },
    })
    expect(r).not.toBeNull()
    expect(resultLine(r!)).toBe(
      'Webhook created, inactive, missing push, last delivery answered 401, ping sent.',
    )
    expect(resultLine({ ...r!, found: false })).toBe('No webhook points at this server for o/r.')
  })
})
