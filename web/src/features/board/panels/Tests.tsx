import { Cell, Empty } from '../../../ui'
import { FlakySection } from '../../flaky/FlakySection'
import { useFlaky } from '../../flaky/api'
import { flakyShares } from '../../flaky/derive'
import { useTestProfile } from '../../livetests/api'
import { Grid } from '../../livetests/ProfilePage'
import { docsAction, GuidedEmpty } from '../../onboarding/empty'
import { drawnAs, panelOf } from '../known'
import { isUnread, NotRead, useOneRepo, Waiting, type PanelProps } from './parts'

const RUNS = 30

const none: Readonly<Record<string, { title: string; why: string }>> = {
  'flaky-shares': {
    title: 'No flaky test found',
    why: 'A test counts as flaky once it failed and passed on the same commit.',
  },
  'flaky-quarantined': {
    title: 'Nothing is quarantined',
    why: 'A test that an admin sets aside is listed here until its quarantine ends.',
  },
}

const Flaky = ({ panel }: PanelProps) => {
  const repo = useOneRepo() ?? ''
  const flaky = useFlaky(repo)
  const { data, error, refetch } = flaky
  if (isUnread(flaky)) return <NotRead panel={panel} error={error} onRetry={refetch} />
  if (panel === 'flaky') return <FlakySection repo={repo} />
  if (!data) return <Waiting panel={panel} />
  const rows =
    panel === 'flaky-quarantined' ? data.quarantined : flakyShares(data).states.filter((s) => s.value > 0)
  const said = none[panel]
  if (rows.length > 0 || !said) return <FlakySection repo={repo} />
  return (
    <Cell id={panel} title={panelOf(panel)?.title ?? panel} data={[]}>
      <Empty title={said.title}>{said.why}</Empty>
    </Cell>
  )
}

const Speed = ({ panel }: PanelProps) => {
  const repo = useOneRepo() ?? ''
  const profile = useTestProfile(repo, RUNS)
  const { data, error, refetch } = profile
  if (isUnread(profile)) return <NotRead panel={panel} error={error} onRetry={refetch} />
  if (!data) return <Waiting panel={panel} />
  if (data.tests > 0) return <Grid p={data} fleet={repo === ''} />
  return (
    <Cell id={drawnAs(panel)} title={panelOf(panel)?.title ?? panel} data={[]}>
      <GuidedEmpty
        title="No per-test results stored yet"
        why="Give the output of the tests to the sampler. The times appear after a run finishes."
        action={docsAction('guide/04-sampler-action.md', 'Connect the test output', '#test-progress')}
      />
    </Cell>
  )
}

/** The panels about the tests of the runs, each alone in its place on a board. */
export const TestsPanel = ({ panel }: PanelProps) =>
  panel.startsWith('flaky') ? <Flaky panel={panel} /> : <Speed panel={panel} />
