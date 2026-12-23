import { describe, expect, it } from 'vite-plus/test'
import { readHookResult, readWebhooks } from './webhooks'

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
          missing_events: ['push'],
        },
        { repo: 'o/q', status: 'weird' },
        7,
      ],
    })
    expect(doc?.canManage).toBe(true)
    expect(doc?.totals).toEqual({ accepted: 3, rejected: 1, mismatches: 2 })
    expect(doc?.repos.map((r) => r.status)).toEqual(['healthy', 'none'])
    expect(doc?.repos[0]?.pollIntervalS).toBe(600)
    expect(doc?.repos.map((r) => r.missingEvents)).toEqual([['push'], []])
  })

  it('refuses a body that is not a health document', () => {
    expect(readWebhooks({ repos: 'x' })).toBeNull()
    expect(readWebhooks(null)).toBeNull()
  })
})

describe('readHookResult', () => {
  it('reads what GitHub said about the hook, and refuses another body', () => {
    expect(
      readHookResult({
        scope: 'o/r',
        action: 'created',
        hook_id: 9,
        ping_sent: true,
        report: { found: true, active: false, missing_events: ['push'], last_status_code: 401 },
      }),
    ).toMatchObject({
      found: true,
      active: false,
      missingEvents: ['push'],
      lastStatusCode: 401,
      pingSent: true,
    })
    expect(readHookResult({ scope: 'o/r' })).toBeNull()
  })
})
