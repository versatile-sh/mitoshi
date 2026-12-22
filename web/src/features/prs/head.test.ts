import { describe, expect, it } from 'vite-plus/test'
import { silentHead } from './head'
import { inConflictContext, listedRun, prCheck, prCommit, prDetail, sha } from './testData'

const ofAnApp = () => prDetail({ checks: [prCheck(1, 'config', { app: 'Dependabot' })] })
const unread = { runs: undefined, failed: false, hasActions: true }

describe('silentHead', () => {
  describe('when a workflow ran on the latest commit', () => {
    it('has nothing to say', () => {
      expect(
        silentHead(prDetail({ checks: [prCheck(1, 'build', { run_id: 5 })] }), undefined, unread),
      ).toBeNull()
    })
  })

  describe('when only the check of an app is there', () => {
    it('does not know yet while the runs of the branch load', () => {
      expect(silentHead(ofAnApp(), undefined, unread)).toBeUndefined()
    })

    it('names the conflict at once, before the runs are known', () => {
      expect(silentHead(ofAnApp(), inConflictContext, unread)).toMatchObject({ last: undefined })
    })

    it('leads to the newest run of the branch', () => {
      const run = listedRun(9, 'ci')
      const runs = { branch: 'b', commits: [prCommit([run], { sha: sha('b') })], more: false }
      expect(silentHead(ofAnApp(), undefined, { ...unread, runs })?.last?.id).toBe(run.id)
    })

    it('has nothing to say in a repository without workflows', () => {
      const runs = { branch: 'b', commits: [], more: false }
      expect(silentHead(ofAnApp(), undefined, { runs, failed: false, hasActions: false })).toBeNull()
    })
  })
})
