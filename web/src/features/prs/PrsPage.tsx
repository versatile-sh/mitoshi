import { useState } from 'react'
import { Header, LivePill } from '../../shell/Header'
import { Cell, Empty, ErrorState, Segmented, Skeleton } from '../../ui'
import { usePrsQuery } from './api'
import { selectPrs, viewCounts, type PrView } from './derive'
import { PrsTable } from './PrsTable'
import './prs.css'

export const PrsPage = ({ repo, mode }: { repo: string; mode: string }) => {
  const [view, setView] = useState<PrView>('open')
  const { data, isLoading, isError, error, refetch } = usePrsQuery({ repo }, { skip: !repo })
  const counts = viewCounts(data ?? [], repo)
  const prs = selectPrs(data ?? [], repo, view)

  return (
    <>
      <Header
        crumbs={
          <>
            <span aria-current="page">{repo || 'no repository'}</span>
            <span className="sep">/</span>
            <span>pull requests</span>
          </>
        }
        live={<LivePill state="static" mode={mode} />}
      />
      <main className="page">
        <Cell
          id="prs"
          span="wide"
          title="Pull requests"
          meta={data ? `${prs.length} shown` : undefined}
          actions={
            <Segmented
              label="State"
              value={view}
              options={[
                { value: 'open', label: `Open ${counts.open}` },
                { value: 'closed', label: `Closed ${counts.closed}` },
                { value: 'all', label: `All ${counts.all}` },
              ]}
              onChange={setView}
            />
          }
        >
          {!repo ? (
            <Empty title="No repository selected">Pick one in the switcher at the top.</Empty>
          ) : isLoading ? (
            <Skeleton lines={8} />
          ) : isError ? (
            <ErrorState error={error} onRetry={() => void refetch()} />
          ) : prs.length === 0 ? (
            <Empty title={view === 'open' ? 'No open pull requests' : 'No pull requests here'}>
              {counts.all > 0
                ? 'Switch the state above to see the others.'
                : 'Pull requests of this repository appear here with the state of their checks.'}
            </Empty>
          ) : (
            <PrsTable prs={prs} />
          )}
        </Cell>
      </main>
    </>
  )
}
