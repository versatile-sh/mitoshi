import { useMemo, useState } from 'react'
import { Badge, Cell, Empty, ErrorState, Page, SearchField, Segmented, Skeleton } from '../../ui'
import { isNotFound } from '../access/api'
import { useAuditQuery } from './api'
import { actionTone, categoryCounts, filterAudit, stamp, type AuditCategory, type AuditEntry } from './derive'
import './audit.css'

const SHOWN = 200

const NoAccess = () => (
  <Cell title="Events">
    <Empty title="You do not have access to the audit log">
      Reading the audit log needs the admin or auditor role on this server. Ask an administrator for access.
    </Empty>
  </Cell>
)

const Table = ({ rows }: { rows: AuditEntry[] }) => (
  <div className="dt-wrap">
    <table className="dt">
      <thead>
        <tr>
          <th scope="col">Time (UTC)</th>
          <th scope="col">Actor</th>
          <th scope="col">Action</th>
          <th scope="col">Target</th>
          <th scope="col">Detail</th>
        </tr>
      </thead>
      <tbody>
        {rows.slice(0, SHOWN).map((e, i) => (
          <tr key={`${e.t}-${i}`}>
            <td className="mono au-nowrap">{stamp(e.t)}</td>
            <td className="mono au-cut" title={e.actor}>
              {e.actor || '–'}
            </td>
            <td>
              <Badge tone={actionTone(e)}>{e.action || 'unknown'}</Badge>
            </td>
            <td className="mono au-cut" title={e.target}>
              {e.target || '–'}
            </td>
            <td className="au-detail muted" title={e.detail}>
              {e.detail ?? '–'}
            </td>
          </tr>
        ))}
      </tbody>
    </table>
  </div>
)

const Events = ({ entries }: { entries: AuditEntry[] }) => {
  const [category, setCategory] = useState<AuditCategory>('all')
  const [search, setSearch] = useState('')
  const counts = useMemo(() => categoryCounts(entries), [entries])
  const rows = useMemo(() => filterAudit(entries, category, search), [entries, category, search])
  const option = (value: AuditCategory, label: string) => ({ value, label: `${label} ${counts[value]}` })
  return (
    <Cell
      id="audit-events"
      title="Events"
      info="Every repository read decision, sign-in, link, logout, webhook purge and audit read, newest first."
      meta={`${rows.length} of ${entries.length}`}
      data={rows}
      actions={
        <div className="au-toolbar">
          <SearchField
            label="Search the audit log"
            placeholder="Search actor, target, detail"
            value={search}
            onChange={setSearch}
          />
          <Segmented
            label="Filter by kind"
            value={category}
            onChange={setCategory}
            options={[
              option('all', 'All'),
              option('denied', 'Denied'),
              option('reads', 'Reads'),
              option('signin', 'Sign-in'),
              option('admin', 'Admin'),
            ]}
          />
        </div>
      }
    >
      {entries.length === 0 ? (
        <Empty title="No events yet">Decisions and sign-ins are recorded here as they happen.</Empty>
      ) : rows.length === 0 ? (
        <Empty title="No event matches">Clear the search or pick another kind.</Empty>
      ) : (
        <>
          <Table rows={rows} />
          {rows.length > SHOWN ? (
            <p className="au-more muted">Showing the newest {SHOWN}. Search to narrow the list.</p>
          ) : null}
        </>
      )}
    </Cell>
  )
}

/** Server audit log with client side search and kind filter. */
export const AuditPage = () => {
  const { data, isLoading, isError, error, refetch } = useAuditQuery()
  return (
    <Page
      title="Audit log"
      subtitle="Who did what on this server, as the audit store recorded it."
      width="wide"
    >
      {isLoading ? (
        <Cell title="Events">
          <Skeleton lines={8} />
        </Cell>
      ) : isError && isNotFound(error) ? (
        <NoAccess />
      ) : isError ? (
        <Cell title="Events">
          <ErrorState error={error} onRetry={() => void refetch()} />
        </Cell>
      ) : (
        <Events entries={data ?? []} />
      )}
    </Page>
  )
}
