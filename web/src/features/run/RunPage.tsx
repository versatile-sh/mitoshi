import { useLiveRun } from '../../api/live'
import { useRunQuery } from '../../api/api'
import { useAppDispatch, useAppSelector } from '../../app/hooks'
import { href, type Route } from '../../app/route'
import { selectJob } from '../../app/uiSlice'
import { useNow } from '../../lib/now'
import { Cell, Empty, Skeleton } from '../../ui'
import { CanvasView } from '../canvas/CanvasView'
import { useRunViewPref, ViewToggle } from '../canvas/viewPref'
import { DiagnosisCell } from '../diagnosis/DiagnosisCell'
import { JobSection } from '../joblog/JobSection'
import { Coverage } from './Coverage'
import { drift, jobs } from './derive'
import { Findings } from './Findings'
import { RunHead } from './RunHead'
import { Shards } from './Shards'
import { Timeline } from './Timeline'
import './run.css'

type RunRoute = Extract<Route, { name: 'run' }>

export const RunPage = ({ route, mode }: { route: RunRoute; mode: string }) => {
  const dispatch = useAppDispatch()
  const key = { repo: route.repo, id: route.id, attempt: route.attempt }
  const { data: view, isLoading, isError } = useRunQuery(key)
  useLiveRun(key)
  const now = useNow()
  const selected = useAppSelector((s) => s.ui.selectedJob)
  const [layout, setLayout] = useRunViewPref()

  if (isLoading || !view)
    return (
      <>
        <main className="page">
          {isError ? (
            <Cell title="Run">
              <Empty title="This run could not be loaded">
                It may be private to you, deleted, or the link is wrong.
              </Empty>
            </Cell>
          ) : (
            <Cell title="Run">
              <Skeleton lines={6} />
            </Cell>
          )}
        </main>
      </>
    )

  const d = drift(view, now)
  const all = jobs(view)
  const fallback = all.find((j) => j.status === 'in_progress') ?? all.find((j) => j.critical) ?? all[0]
  const job = all.find((j) => j.id === (route.job ?? selected)) ?? fallback
  const select = (id: number) => {
    dispatch(selectJob(id))
    if (route.job)
      location.hash = href({ name: 'run', repo: route.repo, id: route.id, attempt: route.attempt })
  }

  return (
    <>
      <main className="page run-page">
        <RunHead view={view} drift={d} />
        <DiagnosisCell view={view} mode={mode} />
        <ViewToggle value={layout} onChange={setLayout} />
        {layout === 'canvas' ? (
          <>
            <CanvasView view={view} drift={d} />
            <div className="bento">
              <Shards view={view} />
              <Coverage view={view} />
            </div>
          </>
        ) : (
          <div className="bento">
            <Timeline view={view} drift={d} selected={job?.id ?? null} onSelect={select} />
            <Findings view={view} onSelect={select} />
            {job ? (
              <JobSection
                key={`${job.id}:${route.step ?? ''}:${route.line ?? ''}`}
                view={view}
                job={job}
                drift={d}
                mode={mode}
                focus={route}
              />
            ) : null}
            <Shards view={view} />
            <Coverage view={view} />
          </div>
        )}
      </main>
    </>
  )
}
