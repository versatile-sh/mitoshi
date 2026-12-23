import type { AuditEntry } from './derive'

/** An event of the log for a test: Ana, a repository of acme, and what the test says about it. */
export const event = (over: Partial<AuditEntry> = {}): AuditEntry => ({
  seq: 1,
  tenant: 'acme',
  t: '2026-12-18T10:00:00Z',
  actor: 'gh|1001/ana',
  action: 'read_runs',
  target: 'acme/payments',
  decision: '',
  hash: 'a1b2c3d4e5f6',
  ...over,
})
