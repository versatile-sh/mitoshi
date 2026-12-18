import { useState } from 'react'
import { Cell, Empty, ErrorState, Page, Segmented, Skeleton } from '../../ui'
import { usePrsQuery } from './api'
import { selectPrs, viewCounts, type PrView } from './derive'
import { PrsTable } from './PrsTable'
import './prs.css'

const viewTitle: Record<PrView, string> = {
  open: 'Open',
  closed: 'Closed and merged',
  all: 'All pull requests',
}

export const PrsPage = ({ repo }: { repo: string }) => {
  const [view, setView] = useState<PrView>('open')
  const { data, isLoading, isError, error, refetch } = usePrsQuery({ repo }, { skip: !repo })
  const counts = viewCounts(data ?? [], repo)
  const prs = selectPrs(data ?? [], repo, view)

  return (
    <Page
      title="Pull requests"
      subtitle={repo ? <span className="mono">{repo}</span> : 'No repository selected'}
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
      <Cell id="prs" title={viewTitle[view]} meta={data ? `${prs.length} shown` : undefined}>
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
    </Page>
  )
}
