import type { KeyboardEvent, ReactNode } from 'react'
import { runHref, type JobPane, type LogFocus } from '../../app/route'
import type { Mode, RunView } from '../../model/types'
import { isModalOpen } from '../../ui'
import { JobCanvas } from './canvas/Canvas'
import { jobs } from './derive'
import type { Groups } from './groups'
import { JobDetail } from './JobDetail'
import { Moving } from './Moving'
import { paneOf, withPane, withPipelineJob, type RunRoute } from './tabs'
import { Timeline } from './Timeline'
import { jobKey } from './timeline'

export type PipelineProps = {
  view: RunView
  mode: Mode
  route: RunRoute
  /** Takes the reader to the next place in the pipeline; `instead` says that it replaces the one on screen. */
  onRoute: (next: RunRoute, instead: boolean) => void
  withQueue: boolean
  onQueue: (on: boolean) => void
  title?: string
  actions?: ReactNode
  groups?: Groups
  onGroups?: (groups: Groups) => void
}

/** The jobs of a run, as a canvas or on a time axis, with the open one beside them. A job opens where it was clicked, a step of it on its log; a second click, Escape or its button close it. */
export const Pipeline = ({
  view,
  mode,
  route,
  onRoute,
  withQueue,
  onQueue,
  title,
  actions,
  groups,
  onGroups,
}: PipelineProps) => {
  const { repo, id, attempt } = view.run
  const picked = route.job === undefined ? undefined : jobs(view).find((j) => j.id === route.job)
  const pick = (job: number | undefined, step?: number) =>
    onRoute(withPipelineJob(route, job, step, paneOf(route, picked?.id)), picked !== undefined)
  const toggle = (job: number, step?: number) =>
    pick(job === picked?.id && step === undefined ? undefined : job, step)
  const showPane = (job: number) => (pane: JobPane, at?: Pick<LogFocus, 'step' | 'line'>) =>
    onRoute(withPane(route, job, pane, at), false)
  const closeOnEscape = (e: KeyboardEvent<HTMLElement>) => {
    if (e.key !== 'Escape' || !picked || isModalOpen()) return
    if (!(e.target instanceof Node) || !e.currentTarget.contains(e.target)) return
    e.preventDefault()
    ;[
      ...document.querySelectorAll<HTMLElement>(
        `[data-tl-key="${jobKey(picked.id)}"], .cv-node.has-pick > .cv-job, .cv-leg[data-job="${picked.id}"]`,
      ),
    ]
      .at(-1)
      ?.focus()
    pick(undefined)
  }
  const named = { ...(title === undefined ? {} : { title }), ...(actions === undefined ? {} : { actions }) }
  return (
    <div
      className={`panel-frame pane-graph${picked ? ' has-detail' : ''}`}
      data-context-run={runHref({ repo, id, attempt })}
      onKeyDown={closeOnEscape}
    >
      {route.tab === 'graph' ? (
        <Timeline
          view={view}
          selected={picked?.id ?? null}
          onSelect={toggle}
          withQueue={withQueue}
          onQueue={onQueue}
          withCaches
          {...named}
          {...(groups ? { groups } : {})}
          {...(onGroups ? { onGroups } : {})}
        />
      ) : (
        <JobCanvas view={view} picked={picked?.id ?? null} onPick={toggle} {...named} />
      )}
      {picked ? (
        <Moving view={picked.status === 'completed' ? null : view}>
          {(d) => (
            <JobDetail
              key={picked.id}
              view={view}
              job={picked}
              drift={d}
              mode={mode}
              route={route}
              picked
              closes
              onPane={showPane(picked.id)}
              onClose={() => pick(undefined)}
            />
          )}
        </Moving>
      ) : null}
    </div>
  )
}
