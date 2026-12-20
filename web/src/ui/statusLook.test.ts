import { describe, expect, it } from 'vite-plus/test'
import { statusLook } from './Badge'

describe('statusLook', () => {
  describe('with a run that waits for an approval', () => {
    it('reads Waiting for approval, not Queued', () => {
      expect(statusLook('waiting').label).toBe('Waiting for approval')
    })
  })

  describe('with a finished run', () => {
    it.each([
      ['success', 'Succeeded', 'ok'],
      ['failure', 'Failed', 'danger'],
      ['timed_out', 'Timed out', 'danger'],
      ['startup_failure', 'Failed to start', 'danger'],
      ['action_required', 'Needs action', 'warn'],
      ['stale', 'Stale', 'neutral'],
      ['cancelled', 'Cancelled', 'neutral'],
      ['skipped', 'Skipped', 'neutral'],
    ] as const)('shows %s as %s with the %s tone', (conclusion, label, tone) => {
      expect(statusLook('completed', conclusion)).toMatchObject({ label, tone })
    })

    it('shows an empty conclusion as Completed', () => {
      expect(statusLook('completed', '').label).toBe('Completed')
    })
  })

  describe('with a run in progress', () => {
    it('reads Running', () => {
      expect(statusLook('in_progress').label).toBe('Running')
    })
  })
})
