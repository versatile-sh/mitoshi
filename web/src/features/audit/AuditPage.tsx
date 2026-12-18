import { useState, type FormEvent } from 'react'
import { useHash } from '../../app/route'
import { Badge, Button, Cell, Empty, ErrorState, LinkButton, Page, Segmented, Skeleton } from '../../ui'
import { isNotFound } from '../access/api'
import { exportUrl, useAuditChainQuery, useAuditPageQuery } from './api'
import { actionTone, chainLook, stamp, type AuditEntry } from './derive'
import {
  emptyFilters,
  filtersHash,
  isFiltered,
  readFilters,
  type AuditFilters,
  type Decision,
} from './filters'
import './audit.css'

const COLUMNS = 5

const NoAccess = () => (
  <Cell title="Events">
    <Empty title="You do not have access to the audit log">
      Reading the audit log needs the admin or auditor role on this server. Ask an administrator for access.
    </Empty>
  </Cell>
)

const ChainBadge = () => {
  const { data, isError } = useAuditChainQuery()
  const look = chainLook(isError ? null : data)
  return (
    <Badge tone={look.tone} title={look.title}>
      {look.label}
    </Badge>
  )
}

const Rows = ({ rows }: { rows: AuditEntry[] }) =>
  rows.map((e) => (
    <tr key={`${e.tenant}-${e.seq}`}>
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
  ))

const Older = ({ filters, cursor }: { filters: AuditFilters; cursor: string }) => {
  const [open, setOpen] = useState(false)
  return open ? (
    <OlderPage filters={filters} cursor={cursor} />
  ) : (
    <tbody>
      <tr>
        <td colSpan={COLUMNS} className="au-loadmore">
          <Button onClick={() => setOpen(true)}>Load older events</Button>
        </td>
      </tr>
    </tbody>
  )
}

const OlderPage = ({ filters, cursor }: { filters: AuditFilters; cursor: string }) => {
  const { data, isLoading, isError, error, refetch } = useAuditPageQuery({ filters, cursor })
  if (isLoading)
    return (
      <tbody>
        <tr>
          <td colSpan={COLUMNS}>
            <Skeleton lines={3} />
          </td>
        </tr>
      </tbody>
    )
  if (isError || !data)
    return (
      <tbody>
        <tr>
          <td colSpan={COLUMNS}>
            <ErrorState error={error} onRetry={() => void refetch()} />
          </td>
        </tr>
      </tbody>
    )
  return (
    <>
      <tbody>
        <Rows rows={data.entries} />
      </tbody>
      {data.more && data.next ? <Older filters={filters} cursor={data.next} /> : null}
    </>
  )
}

const Table = ({ filters, rows, next }: { filters: AuditFilters; rows: AuditEntry[]; next: string }) => (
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
        <Rows rows={rows} />
      </tbody>
      {next ? <Older filters={filters} cursor={next} /> : null}
    </table>
  </div>
)

const decisions: { value: Decision; label: string }[] = [
  { value: '', label: 'All' },
  { value: 'allow', label: 'Allowed' },
  { value: 'deny', label: 'Denied' },
]

const Field = ({
  label,
  value,
  onChange,
  type = 'text',
  placeholder,
}: {
  label: string
  value: string
  onChange: (v: string) => void
  type?: 'text' | 'date'
  placeholder?: string
}) => (
  <label className="au-field">
    <span className="muted">{label}</span>
    <input type={type} value={value} placeholder={placeholder} onChange={(e) => onChange(e.target.value)} />
  </label>
)

const FilterForm = ({ applied }: { applied: AuditFilters }) => {
  const [draft, setDraft] = useState(applied)
  const set = (patch: Partial<AuditFilters>) => setDraft((d) => ({ ...d, ...patch }))
  const apply = (e: FormEvent) => {
    e.preventDefault()
    location.hash = filtersHash(draft)
  }
  return (
    <form className="au-filters" onSubmit={apply} aria-label="Filter the audit log">
      <Field
        label="Actor"
        value={draft.actor}
        onChange={(actor) => set({ actor })}
        placeholder="login or subject"
      />
      <Field
        label="Action"
        value={draft.action}
        onChange={(action) => set({ action })}
        placeholder="read_runs"
      />
      <Field
        label="Resource"
        value={draft.resource}
        onChange={(resource) => set({ resource })}
        placeholder="owner/name"
      />
      <Field label="Since" type="date" value={draft.since} onChange={(since) => set({ since })} />
      <Field label="Until" type="date" value={draft.until} onChange={(until) => set({ until })} />
      <Segmented
        label="Decision"
        value={draft.decision}
        options={decisions}
        onChange={(decision) => set({ decision })}
      />
      <div className="au-filter-actions">
        <Button type="submit" variant="primary">
          Apply
        </Button>
        {isFiltered(applied) ? (
          <LinkButton href={filtersHash(emptyFilters)} icon="x">
            Clear
          </LinkButton>
        ) : null}
      </div>
    </form>
  )
}

const Exports = ({ filters }: { filters: AuditFilters }) => (
  <div className="au-toolbar">
    <ChainBadge />
    <LinkButton href={exportUrl(filters, 'csv')} icon="download" download>
      CSV
    </LinkButton>
    <LinkButton href={exportUrl(filters, 'ndjson')} icon="download" download>
      NDJSON
    </LinkButton>
  </div>
)

const Events = ({ filters }: { filters: AuditFilters }) => {
  const { data, isLoading, isError, error, refetch } = useAuditPageQuery({ filters, cursor: '' })
  const body = isLoading ? (
    <Skeleton lines={8} />
  ) : isError && isNotFound(error) ? (
    <NoAccess />
  ) : isError || !data ? (
    <ErrorState error={error} onRetry={() => void refetch()} />
  ) : data.entries.length === 0 ? (
    <Empty title={isFiltered(filters) ? 'No event matches' : 'No events yet'}>
      {isFiltered(filters)
        ? 'Clear the filters or widen the dates.'
        : 'Decisions and sign-ins are recorded here as they happen.'}
    </Empty>
  ) : (
    <Table filters={filters} rows={data.entries} next={data.more ? data.next : ''} />
  )
  return (
    <Cell
      id="audit-events"
      title="Events"
      info="Every repository read decision, sign-in, link, logout, webhook purge, export and audit read, newest first. Each row links to the one before it by hash."
      meta={data ? `${data.entries.length}${data.more ? '+' : ''}` : undefined}
      data={data?.entries}
      actions={isError && isNotFound(error) ? undefined : <Exports filters={filters} />}
    >
      {body}
    </Cell>
  )
}

/** Server audit log: server side filters kept in the URL, cursor pages, chain status and export. */
export const AuditPage = () => {
  const hash = useHash()
  const filters = readFilters(hash)
  return (
    <Page
      title="Audit log"
      subtitle="Who did what on this server, as the audit store recorded it. Filters live in the address."
      width="wide"
    >
      <FilterForm key={hash} applied={filters} />
      <Events key={filtersHash(filters)} filters={filters} />
    </Page>
  )
}
