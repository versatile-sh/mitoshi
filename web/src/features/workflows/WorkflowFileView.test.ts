import { describe, expect, it } from 'vite-plus/test'
import type { FindingGroup } from '../insights/types'
import { placeFindings } from './WorkflowFileView'

const group = (target: string): FindingGroup => ({
  detector: 'SET001',
  target,
  repo: 'o/r',
  workflow: 'ci',
  title: 'x',
  severity: 'low',
  confidence: 'high',
  count: 1,
  runs: 1,
  saving_s: 0,
  saving_usd: 0,
  per_week_s: null,
  per_week_usd: null,
  basis_days: 7,
  first_seen: '',
  last_seen: '',
  trend: 'steady',
  worst: { repo: 'o/r', run_id: 1, attempt: 1, saving_s: 0 },
  occurrence: null,
})

describe('placeFindings', () => {
  const text = 'on: push\njobs:\n  test:\n    name: test (shard ${{ matrix.shard }})\n  lint:\n    runs-on: x\n'

  it('anchors a finding to the line of its job and keeps the others loose', () => {
    const { notes, loose } = placeFindings(text, [group('test (shard 2)'), group('lint'), group('deploy')])
    expect([...notes.keys()]).toEqual([3, 5])
    expect(notes.get(3)?.map((g) => g.target)).toEqual(['test (shard 2)'])
    expect(loose.map((g) => g.target)).toEqual(['deploy'])
  })
})
