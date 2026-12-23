import { memo, Suspense, useMemo, type ReactNode } from 'react'
import { boardParts } from '../../app/pages'
import { HeldRepoProvider } from '../../app/route'
import { useVariables, variableLabel } from '../../app/variables'
import { Boundary, Cell, Empty, ErrorState, PanelPlaceProvider, usePanelPlace } from '../../ui'
import { useAllRepos } from '../workspace/org'
import { leftOutOf, type PanelInfo } from './catalog'
import { drawnAs, usePanel } from './known'
import { Waiting } from './panels/parts'

type PanelBodyProps = { panel: string; repo: string | undefined; isHidden?: boolean }

const list = new Intl.ListFormat('en', { style: 'long', type: 'conjunction' })

const Said = ({ panel, title, what, why }: { panel: string; title: string; what: string; why: string }) => (
  <Cell id={drawnAs(panel)} title={title}>
    <Empty title={what}>{why}</Empty>
  </Cell>
)

const useLeftOut = (info: PanelInfo): string => {
  const variables = useVariables()
  return useMemo(() => {
    const names = leftOutOf(info, variables).map((k) => variableLabel[k].toLowerCase())
    return names.length > 0 ? `This panel does not follow the filter by ${list.format(names)}.` : ''
  }, [info, variables])
}

const Told = ({ info, children }: { info: PanelInfo; children: ReactNode }) => {
  const place = usePanelPlace()
  const leavesOut = useLeftOut(info)
  const told = useMemo(() => (place && leavesOut ? { ...place, leavesOut } : place), [place, leavesOut])
  return <PanelPlaceProvider value={told}>{children}</PanelPlaceProvider>
}

/** One panel of a board, held to its repository when it has one. A panel this version does not know, or about a repository the reader may not see, whose name a shared dashboard keeps to itself, says so and asks for nothing. */
export const PanelBody = memo(function PanelBody({ panel, repo, isHidden = false }: PanelBodyProps) {
  const info = usePanel(panel)
  const seen = useAllRepos()
  if (!info)
    return (
      <Said
        panel={panel}
        title={panel}
        what="Not known here"
        why={
          panel.includes(':')
            ? 'The extension that adds this panel is not in force.'
            : 'This version of Mitoshi has no panel of this name.'
        }
      />
    )
  if (isHidden || (repo !== undefined && !seen.includes(repo)))
    return (
      <Said
        panel={panel}
        title={info.title}
        what="Not visible to you"
        why={`${isHidden ? 'Its repository' : repo} is not among the repositories you can see here.`}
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
      <HeldRepoProvider value={info.everywhere ? null : (repo ?? null)}>
        <Told info={info}>
          <Suspense fallback={<Waiting panel={panel} />}>
            <Panel panel={panel} />
          </Suspense>
        </Told>
      </HeldRepoProvider>
    </Boundary>
  )
})
