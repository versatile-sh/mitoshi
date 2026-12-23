import { useFlaky } from '../../flaky/api'
import { FlakyPanel } from '../../flaky/FlakyPanel'
import { useTestProfile } from '../../livetests/api'
import { speedOf, SpeedPanel } from '../../livetests/SpeedPanel'
import { drawnAs } from '../known'
import { isUnread, NotRead, useOneRepo, Waiting, type PanelProps } from './parts'

const RUNS = 30

const Flaky = ({ panel }: PanelProps) => {
  const repo = useOneRepo() ?? ''
  const flaky = useFlaky(repo)
  const { data, error, refetch } = flaky
  if (isUnread(flaky)) return <NotRead panel={panel} error={error} onRetry={refetch} />
  if (!data) return <Waiting panel={panel} />
  return (
    <FlakyPanel
      list={panel === 'flaky' ? 'flaky' : 'quarantined'}
      report={data}
      repo={repo}
      onRetry={refetch}
    />
  )
}

const Speed = ({ panel }: PanelProps) => {
  const repo = useOneRepo() ?? ''
  const profile = useTestProfile(repo, RUNS)
  const { data, error, refetch } = profile
  if (isUnread(profile)) return <NotRead panel={panel} error={error} onRetry={refetch} />
  if (!data) return <Waiting panel={panel} />
  return <SpeedPanel id={drawnAs(panel)} list={speedOf[panel] ?? 'slowest'} data={data} repo={repo} />
}

/** The panels about the tests of the runs, each alone in its place on a board. */
export const TestsPanel = ({ panel }: PanelProps) =>
  panel.startsWith('flaky') ? <Flaky panel={panel} /> : <Speed panel={panel} />
