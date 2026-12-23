import { memo, Suspense } from 'react'
import { boardParts } from '../../app/pages'
import { HeldRepoProvider } from '../../app/route'
import { Boundary, Cell, Empty, ErrorState, Skeleton, Stat } from '../../ui'
import { useAllRepos } from '../workspace/org'
import { drawnAs, panelOf, type PanelInfo } from './catalog'

type PanelBodyProps = { panel: string; repo: string | undefined }

const Waiting = ({ panel, info }: { panel: string; info: PanelInfo }) =>
  info.shape === 'figure' ? (
    <Stat id={drawnAs(panel)} title={info.title} info={info.asks} value="–" sub="Loading…" />
  ) : (
    <Cell id={drawnAs(panel)} title={info.title} body={info.shape}>
      <Skeleton lines={5} />
    </Cell>
  )

const Said = ({ panel, title, what, why }: { panel: string; title: string; what: string; why: string }) => (
  <Cell id={drawnAs(panel)} title={title}>
    <Empty title={what}>{why}</Empty>
  </Cell>
)

/** One panel of a board, held to its repository when it has one. A panel this version does not know, or about a repository the reader may not see, says so and asks for nothing. */
export const PanelBody = memo(function PanelBody({ panel, repo }: PanelBodyProps) {
  const info = panelOf(panel)
  const seen = useAllRepos()
  if (!info)
    return (
      <Said
        panel={panel}
        title={panel}
        what="Not known here"
        why="This version of Mitoshi has no panel of this name."
      />
    )
  if (repo !== undefined && !seen.includes(repo))
    return (
      <Said
        panel={panel}
        title={info.title}
        what="Nothing to show"
        why={`${repo} is not among the repositories you can see here.`}
      />
    )
  const Panel = boardParts[info.from]
  return (
    <Boundary
      resetKey={`${panel} ${repo ?? ''}`}
      fallback={({ error, reset }) => (
        <Cell id={drawnAs(panel)} title={info.title}>
          <ErrorState error={error} onRetry={reset} />
        </Cell>
      )}
    >
      <HeldRepoProvider value={repo ?? null}>
        <Suspense fallback={<Waiting panel={panel} info={info} />}>
          <Panel panel={panel} />
        </Suspense>
      </HeldRepoProvider>
    </Boundary>
  )
})
