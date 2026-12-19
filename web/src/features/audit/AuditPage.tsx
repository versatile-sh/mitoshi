import { useState, type FormEvent } from 'react'
import { go } from '../../app/navigate'
import { useHash } from '../../app/route'
import {
  Badge,
  Button,
  Cell,
  ErrorState,
  LinkButton,
  NoAccess,
  Page,
  Segmented,
  Skeleton,
  Table,
  TextField,
  Tip,
  Toolbar,
} from '../../ui'
import { isNotFound } from '../../lib/problem'
import { exportUrl, useAuditChainQuery, useAuditPageQuery } from './api'
import { actionTone, chainLook, type AuditEntry } from './derive'
import { stamp } from '../../model/read'
import {
  emptyFilters,
  filtersHash,
  isFiltered,
  readFilters,
  type AuditFilters,
  type Decision,
} from './filters'
import { ClipText } from '../fleet/ClipText'
import './audit.css'
import { GuidedEmpty, docsAction, routeAction } from '../onboarding/empty'

const COLUMNS = 5

const ChainBadge = () => {
  const { data, isError } = useAuditChainQuery()
  const look = chainLook(isError ? null : data)
  return (
    <Tip tip={look.title}>
      <Badge tone={look.tone}>{look.label}</Badge>
    </Tip>
  )
}

const Rows = ({ rows }: { rows: AuditEntry[] }) =>
  rows.map((e) => (
    <tr key={`${e.tenant}-${e.seq}`}>
      <td className="mono au-nowrap">{stamp(e.t)}</td>
      <td className="mono au-cut">
        <ClipText>{e.actor || '–'}</ClipText>
      </td>
      <td>
        <Badge tone={actionTone(e)}>{e.action || 'unknown'}</Badge>
      </td>
      <td className="mono au-cut">
        <ClipText>{e.target || '–'}</ClipText>
      </td>
      <td className="au-detail muted">
        <ClipText>{e.detail ?? '–'}</ClipText>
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

const AuditTable = ({ filters, rows, next }: { filters: AuditFilters; rows: AuditEntry[]; next: string }) => (
  <Table sticky>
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
  </Table>
)

const decisions: { value: Decision; label: string }[] = [
  { value: '', label: 'All' },
  { value: 'allow', label: 'Allowed' },
  { value: 'deny', label: 'Denied' },
]

const FilterForm = ({ applied }: { applied: AuditFilters }) => {
  const [draft, setDraft] = useState(applied)
  const set = (patch: Partial<AuditFilters>) => setDraft((d) => ({ ...d, ...patch }))
  const apply = (e: FormEvent) => {
    e.preventDefault()
    go(filtersHash(draft))
  }
  return (
    <form className="au-filters" onSubmit={apply} aria-label="Filter the audit log">
      <TextField
        label="Actor"
        value={draft.actor}
        onChange={(actor) => set({ actor })}
        placeholder="login or subject"
      />
      <TextField
        label="Action"
        value={draft.action}
        onChange={(action) => set({ action })}
        placeholder="read_runs"
      />
      <TextField
        label="Resource"
        value={draft.resource}
        onChange={(resource) => set({ resource })}
        placeholder="owner/name"
      />
      <TextField label="Since" type="date" value={draft.since} onChange={(since) => set({ since })} />
      <TextField label="Until" type="date" value={draft.until} onChange={(until) => set({ until })} />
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
  <Toolbar>
    <ChainBadge />
    <LinkButton href={exportUrl(filters, 'csv')} icon="download" download>
      CSV
    </LinkButton>
    <LinkButton href={exportUrl(filters, 'ndjson')} icon="download" download>
      NDJSON
    </LinkButton>
  </Toolbar>
)

const Events = ({ filters }: { filters: AuditFilters }) => {
  const { data, isLoading, isError, error, refetch } = useAuditPageQuery({ filters, cursor: '' })
  const body = isLoading ? (
    <Skeleton lines={8} />
  ) : isError && isNotFound(error) ? (
    <NoAccess cell="Events" what="the audit log" need="Reading the audit log" roles="admin or auditor" />
  ) : isError || !data ? (
    <ErrorState error={error} onRetry={() => void refetch()} />
  ) : data.entries.length === 0 ? (
    <GuidedEmpty
      title={isFiltered(filters) ? 'No event matches' : 'No events yet'}
      why={
        isFiltered(filters)
          ? 'No recorded event fits these filters.'
          : 'Decisions and sign-ins are recorded here as they happen.'
      }
      action={
        isFiltered(filters)
          ? routeAction({ name: 'settings', tab: 'audit' }, 'Clear the filters')
          : docsAction('AUTHZ.md', 'Read what is recorded', '#audit')
      }
    />
  ) : (
    <AuditTable filters={filters} rows={data.entries} next={data.more ? data.next : ''} />
  )
  return (
    <Cell
      id="audit-events"
      size="flow"
      reason="The events are the content of this page, which scrolls."
      title="Events"
      info="Every repository read decision, sign-in, link, logout, webhook purge, export and audit read, newest first. Each row links to the one before it by hash."
      meta={data ? `${data.entries.length}${data.more ? '+' : ''}` : undefined}
      metaReserve="000"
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
