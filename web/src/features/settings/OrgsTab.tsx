import { toProblem } from '../../lib/problem'
import { Avatar, Banner, Cell, ErrorState, Empty, Skeleton, Switch } from '../../ui'
import { countLabel, everyOwner, isTicked, toggled, type OrgsDoc } from './orgsModel'
import { useOrgsQuery, useSaveOrgsMutation } from './orgsApi'

/** The organization choice form for one loaded document. */
export const OrgsBody = ({ doc }: { doc: OrgsDoc }) => {
  const [save, state] = useSaveOrgsMutation()
  const problem = state.error ? toProblem(state.error) : null
  const everything = doc.selected.length === 0
  const locked = doc.pinned
  const put = (owners: string[]) => {
    if (state.isLoading || locked) return
    void save({ version: doc.version, owners })
  }
  return (
    <div className="st-stack">
      {doc.pinned ? (
        <Banner tone="info" icon="info">
          The organizations are fixed by {doc.pinnedReason || 'the server configuration'}. Change it there to
          edit them here.
        </Banner>
      ) : null}
      {doc.persisted || doc.pinned ? null : (
        <Banner tone="info" icon="info">
          This server has no settings database, so the choice is kept in memory and is lost when it restarts.
        </Banner>
      )}
      {doc.ownersError ? <Banner tone="warn">{doc.ownersError}</Banner> : null}
      {problem ? (
        <Banner tone="danger">
          {problem.title}
          {problem.detail ? `: ${problem.detail}` : ''}
        </Banner>
      ) : null}
      <Switch
        label="Show every organization"
        checked={everything && !locked}
        onChange={(on) => put(on ? [] : everyOwner(doc.owners))}
      />
      <ul className="st-orgs" aria-label="Organizations">
        {doc.owners.map((o) => (
          <li key={o.login}>
            <label className="st-org">
              <input
                type="checkbox"
                checked={isTicked(doc.selected, o.login)}
                disabled={locked}
                onChange={(e) => put(toggled(doc.selected, o.login, e.target.checked))}
              />
              <Avatar name={o.login} github />
              <span className="st-org-name truncate">{o.login}</span>
              <span className="mono muted st-org-count">{countLabel(o.repos, doc.partial)} repos</span>
            </label>
          </li>
        ))}
      </ul>
      <p className="st-hint">
        {everything
          ? 'Every organization your token can see is followed. Tick some to follow only those.'
          : 'Unticked organizations are hidden and no longer polled. Repositories you follow by hand always stay.'}
        {doc.partial
          ? ' GitHub returned only the most recently pushed repositories, so counts are a minimum.'
          : ''}
      </p>
    </div>
  )
}

/** Settings tab that chooses which GitHub organizations the server shows and polls. */
export const OrgsTab = () => {
  const { data, isLoading, isError, error, refetch } = useOrgsQuery()
  return (
    <Cell
      size="fill"
      title="Organizations"
      info="Which owners of repositories this server shows and polls. A server started with --org, or with discover.orgs in its config, fixes this."
      meta={data ? <span className="mono muted">{data.owners.length}</span> : undefined}
    >
      {isLoading ? (
        <Skeleton lines={5} />
      ) : isError ? (
        <ErrorState error={error} onRetry={() => void refetch()} />
      ) : data ? (
        <OrgsBody doc={data} />
      ) : (
        <Empty title="No organization list">
          This server does not discover repositories, so there is nothing to choose from.
        </Empty>
      )}
    </Cell>
  )
}
