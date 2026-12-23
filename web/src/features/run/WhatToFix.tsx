import { href } from '../../app/route'
import { Badge, RouteLink, SeverityBadge } from '../../ui'
import { Said } from '../fleet/Said'
import type { Fix, Fixes } from './fixes'
import './whatToFix.css'

const Row = ({ fix, first }: { fix: Fix; first: boolean }) => (
  <li className="brief-row" data-context={fix.context}>
    {fix.mark === 'failed' ? <Badge tone="danger">failed</Badge> : <SeverityBadge severity={fix.mark} />}
    <span className="brief-name">
      <RouteLink to={href(fix.to)} className="brief-title goes row-link">
        {fix.title}
      </RouteLink>
      {fix.text ? <span className="brief-text">{fix.text}</span> : null}
      <span className="brief-place">{fix.place}</span>
      {first && fix.next ? (
        <span className="brief-next">
          <b>What to do:</b> <Said text={fix.next} />
        </span>
      ) : null}
    </span>
    {fix.saving ? <span className="brief-save mono">{fix.saving}</span> : null}
  </li>
)

/** What to fix in a run, for a panel beside others: how bad, what and where, what happened, and the time a fix saves; for the first one also what to do. A row opens its failure or its finding in the tab that has all of it. */
export const WhatToFix = ({ list, rest }: Pick<Fixes, 'list' | 'rest'>) => (
  <div className="brief">
    <div className="brief-head" aria-hidden>
      <span>Severity</span>
      <span>What was found</span>
      {list.some((f) => f.saving) ? <span>Saving</span> : null}
    </div>
    <ul className="brief-list">
      {list.map((f, i) => (
        <Row key={f.id} fix={f} first={i === 0} />
      ))}
    </ul>
    {rest ? <p className="list-rest">{rest}</p> : null}
  </div>
)
