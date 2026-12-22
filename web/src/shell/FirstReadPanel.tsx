import { useState } from 'react'
import { href } from '../app/route'
import { useRefreshBusy, useRefreshNow } from '../app/refresh'
import {
  firstReadText,
  isConnectionProblem,
  refusalLines,
  type FirstRead,
  type Refusal,
} from '../features/fleet/firstRead'
import { Banner, Button, Cell, Empty, LinkButton, Meter, RouteLink } from '../ui'

const wayOut = (refusals: readonly Refusal[]) =>
  isConnectionProblem(refusals)
    ? { to: href({ name: 'settings', tab: 'tokens' }), label: 'Check the GitHub connection' }
    : { to: href({ name: 'settings', tab: 'general' }), label: 'Change the followed repositories' }

const TryAgain = () => {
  const refresh = useRefreshNow()
  const busy = useRefreshBusy()
  return (
    <Button icon="refresh" className={busy ? 'is-spinning' : ''} aria-disabled={busy} onClick={refresh}>
      Try again
    </Button>
  )
}

/** Stands in for a page while none of its data was read yet: what Mitoshi is doing, or why GitHub refused and what to do about it. */
export const FirstReadPanel = ({ read }: { read: FirstRead }) => {
  const { title, why } = firstReadText(read)
  const refused = read.state === 'refused'
  const out = wayOut(read.refusals)
  return (
    <div className="page-body fill-grid">
      <Cell id="first-read" size="fill" title={refused ? 'GitHub refused' : 'First reading'}>
        <div className="first-read" role="status">
          <Empty title={title}>{why}</Empty>
          {refused ? (
            <div className="first-read-actions">
              <TryAgain />
              <LinkButton href={out.to}>{out.label}</LinkButton>
            </div>
          ) : (
            <Meter
              value={read.total === 0 ? 0 : (100 * read.done) / read.total}
              label={title}
              indeterminate={read.done === 0}
            />
          )}
        </div>
      </Cell>
    </div>
  )
}

/** The notice, above pages that do have data, that GitHub refused some of the followed repositories. */
export const RefusalNotice = ({ refusals }: { refusals: readonly Refusal[] }) => {
  const [dismissed, setDismissed] = useState('')
  const key = refusals.map((r) => `${r.repo}:${r.problem}`).join()
  if (refusals.length === 0 || dismissed === key) return null
  const out = wayOut(refusals)
  return (
    <Banner tone="warn" onDismiss={() => setDismissed(key)}>
      {refusalLines(refusals).join(' ')} <RouteLink to={out.to}>{out.label}</RouteLink>
    </Banner>
  )
}
