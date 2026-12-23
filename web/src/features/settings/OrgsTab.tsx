import { useState } from 'react'
import { isNotFound, toProblem } from '../../lib/problem'
import { Avatar, SearchField, Segmented } from '../../ui'
import { draftStore } from './drafts'
import { useLock } from './lock'
import { Notice } from './Notice'
import {
  changedOwners,
  countLabel,
  everyOwner,
  isTicked,
  toggled,
  type OrgsDoc,
  type OrgsPut,
} from './orgsModel'
import { useOrgsQuery, useSaveOrgsMutation } from './orgsApi'
import { SaveBar } from './SaveBar'
import { Setting } from './Setting'
import { Group, Sheet } from './Sheet'
import { refusedBar } from './stale'

const SEARCH_FROM = 8

const drafts = draftStore<string[] | null>(null)

type Saver = {
  saving: boolean
  saved: boolean
  error: unknown
  save: (put: OrgsPut) => void
  reload: () => void
}

/** The choice of organizations for one loaded document: all of them, or the ticked ones; it waits for Save. */
export const OrgsBody = ({ doc, saver }: { doc: OrgsDoc; saver: Saver }) => {
  const [query, setQuery] = useState('')
  const chosen = drafts.use() ?? doc.selected
  const all = chosen.length === 0
  const changes = changedOwners(doc.selected, chosen)
  const problem = saver.error ? toProblem(saver.error) : null
  const locked = useLock(
    doc.pinned ? `Fixed by ${doc.pinnedReason || 'the configuration of the server'}. Change it there.` : '',
  )
  const shown = doc.owners.filter((o) => o.login.toLowerCase().includes(query.trim().toLowerCase()))
  const put = (owners: string[]) => drafts.edit(() => owners)
  return (
    <Sheet
      tab="orgs"
      locked={locked}
      onSave={() => {
        if (changes > 0) saver.save({ version: doc.version, owners: chosen })
      }}
      foot={
        <SaveBar
          changes={changes}
          saving={saver.saving}
          {...(saver.saved ? { saved: 'Saved. The server reads these organizations now.' } : {})}
          {...refusedBar(problem, { drop: drafts.clear, reload: saver.reload })}
          {...(doc.persisted ? {} : { rest: 'Kept in memory: lost when the server restarts' })}
        />
      }
    >
      <Group title="Follow">
        <Setting
          id="orgs"
          label="Organizations to follow"
          help={
            all
              ? 'Every organization that the token of the server sees, the ones that come later too.'
              : 'The others are hidden and no longer read. Repositories followed by name always stay.'
          }
          aside={doc.ownersError ? <span className="field-error">{doc.ownersError}</span> : null}
        >
          <Segmented<'all' | 'some'>
            label="Organizations to follow"
            value={all ? 'all' : 'some'}
            options={[
              { value: 'all', label: 'Every one' },
              { value: 'some', label: 'Only some' },
            ]}
            onChange={(v) => {
              if (!locked) put(v === 'all' ? [] : everyOwner(doc.owners))
            }}
          />
        </Setting>
      </Group>
      <Group
        title="Organizations"
        note={
          doc.partial
            ? `${doc.owners.length} seen. GitHub lists only the repositories pushed last, so the counts are a minimum.`
            : `${doc.owners.length} seen by the token`
        }
        {...(doc.owners.length >= SEARCH_FROM
          ? {
              tools: (
                <SearchField
                  label="Search the organizations"
                  placeholder="Search by name"
                  value={query}
                  onChange={setQuery}
                />
              ),
            }
          : {})}
      >
        <ul className="st-list" aria-label="Organizations">
          {shown.map((o) => (
            <li key={o.login}>
              <label className="st-row st-org">
                <span className="st-check">
                  <input
                    type="checkbox"
                    checked={all || isTicked(chosen, o.login)}
                    disabled={locked !== '' || all || (chosen.length === 1 && isTicked(chosen, o.login))}
                    onChange={(e) => put(toggled(chosen, o.login, e.target.checked))}
                  />
                  <Avatar name={o.login} github />
                  <span className="truncate">{o.login}</span>
                </span>
                <span className="muted">
                  {countLabel(o.repos, doc.partial)}{' '}
                  {o.repos === 1 && !doc.partial ? 'repository' : 'repositories'}
                </span>
              </label>
            </li>
          ))}
        </ul>
        {shown.length === 0 ? <p className="st-row muted">No organization has that name.</p> : null}
      </Group>
    </Sheet>
  )
}

/** Settings section that chooses which GitHub organizations the server shows and reads. */
export const OrgsTab = () => {
  const { data, isLoading, isError, error, refetch } = useOrgsQuery()
  const [save, state] = useSaveOrgsMutation()
  if (isLoading) return <Notice tab="orgs" loading />
  if ((isError && isNotFound(error)) || (!isError && !data))
    return (
      <Notice
        tab="orgs"
        title="This server follows repositories one by one"
        why={
          <>
            It does not look for the repositories of an organization by itself, so there is no list to choose
            from. Start it with <code className="mono">--discover</code> to follow whole organizations.
          </>
        }
      />
    )
  if (isError || !data) return <Notice tab="orgs" error={error} onRetry={() => void refetch()} />
  return (
    <OrgsBody
      doc={data}
      saver={{
        saving: state.isLoading,
        saved: state.isSuccess,
        error: state.error,
        save: (put) => {
          const done = drafts.send()
          void save(put).then(({ error: refused }) => refused ?? done())
        },
        reload: () => {
          state.reset()
          drafts.clear()
          void refetch()
        },
      }}
    />
  )
}
