import { useState } from 'react'
import { useConfig } from '../../app/config'
import { isOnDemand } from '../../app/refresh'
import { href } from '../../app/route'
import { plural } from '../../lib/format'
import { RELATIVE_TICK_MS, useNow } from '../../lib/now'
import { toProblem, wordsOf } from '../../lib/problem'
import { Button, ClipLink, Icon, SearchField, Tip } from '../../ui'
import { NoFollowedRepos } from '../onboarding/empty'
import { Group, useLocked } from '../settings/Sheet'
import { settingRow, showSetting } from '../settings/settingAnchor'
import { useSetupWebhookMutation, useVerifyWebhookMutation } from './api'
import { CALLBACK } from './GithubLink'
import type { RunSource } from './read'
import { hookAnswer, hookIsFine, readings, type RepoReading } from './reading'
import type { HookResult, WebhooksDoc } from './webhooks'

const SEARCH_FROM = 8

/** The repositories whose name holds every word of the search. */
export const readingsNamed = (all: readonly RepoReading[], query: string): RepoReading[] => {
  const words = query.toLowerCase().split(/\s+/).filter(Boolean)
  return all.filter((r) => words.every((w) => r.repo.toLowerCase().includes(w)))
}

const Requests = ({ r }: { r: RepoReading }) => {
  const text = `${plural(r.requests, 'request')} in the last hour`
  return r.detail ? (
    <Tip tip={r.detail}>
      <span className="ig-asked">{text}</span>
    </Tip>
  ) : (
    <span className="ig-asked">{text}</span>
  )
}

type EventsProps = { r: RepoReading; address: string; known: boolean }

const EventsButton = ({ r, address, known }: EventsProps) => {
  const [result, setResult] = useState<HookResult | null>(null)
  const [setup, settingUp] = useSetupWebhookMutation()
  const [verify, verifying] = useVerifyWebhookMutation()
  const locked = useLocked() !== ''
  const busy = settingUp.isLoading || verifying.isLoading
  const arrives = r.hook?.status === 'healthy'
  const missing = (result ?? r.hook)?.missingEvents ?? []
  const fine = arrives && (result === null ? missing.length === 0 : !result.found || hookIsFine(result))
  const adds = arrives && !fine && missing.length > 0
  const failed = settingUp.error ?? verifying.error
  const ask = async () => {
    if (!known && address.trim() === '') {
      const row = settingRow(CALLBACK)
      if (row) showSetting(row)
      return
    }
    setResult(null)
    settingUp.reset()
    verifying.reset()
    const body = { scope: r.repo, ping: !fine, ...(address.trim() ? { callback_url: address.trim() } : {}) }
    const said = await (fine ? verify(body) : setup(body)).unwrap().catch(() => null)
    setResult(said)
  }
  return (
    <>
      <Button
        variant="ghost"
        busy={busy}
        busyLabel={fine ? 'Checking' : adds ? 'Adding' : 'Setting up'}
        disabled={locked}
        aria-label={
          fine
            ? `Check the events of ${r.repo}`
            : adds
              ? `Add the missing events of ${r.repo}`
              : `Set up the events of ${r.repo}`
        }
        onClick={() => void ask()}
      >
        {fine ? 'Check events' : adds ? 'Add events' : 'Set up events'}
      </Button>
      <span className="ig-said" role="status">
        {failed ? (
          <span className="field-error">{wordsOf(toProblem(failed))}</span>
        ) : result ? (
          hookAnswer(result, arrives)
        ) : null}
      </span>
    </>
  )
}

const Row = ({ r, hooks, address }: { r: RepoReading; hooks: WebhooksDoc | null; address: string }) => (
  <li>
    <div className="st-row ig-repo">
      <ClipLink
        className="mono st-repo goes"
        to={href({ name: 'repo', repo: r.repo, tab: 'overview' })}
        tip={r.repo}
      >
        {r.repo}
      </ClipLink>
      <span className="ig-how" data-tone={r.tone}>
        {r.tone ? <Icon name="alert" size={14} /> : null}
        {r.how}
      </span>
      <Requests r={r} />
      {hooks?.canManage ? <EventsButton r={r} address={address} known={hooks.callbackUrl !== ''} /> : null}
    </div>
  </li>
)

export type RepoReadingsProps = {
  sources: readonly RunSource[]
  hooks: WebhooksDoc | null
  address: string
}

/** Every repository with the way this server learns of its runs and what that costs, the ones with a trouble first. */
export const RepoReadings = ({ sources, hooks, address }: RepoReadingsProps) => {
  const now = useNow(RELATIVE_TICK_MS)
  const onDemand = isOnDemand(useConfig())
  const [query, setQuery] = useState('')
  const all = readings(sources, hooks?.repos ?? [], { now, onDemand })
  const shown = readingsNamed(all, query)
  const used = all.reduce((sum, r) => sum + r.requests, 0)
  const count = plural(all.length, 'repository', 'repositories')
  return (
    <Group
      id="sources"
      title="How each repository is read"
      note={
        query.trim()
          ? `${shown.length} of ${count}`
          : `${count}, ${plural(used, 'GitHub request')} in the last hour.`
      }
      {...(all.length >= SEARCH_FROM
        ? {
            tools: (
              <SearchField
                label="Search the repositories"
                placeholder="Search by name"
                value={query}
                onChange={setQuery}
              />
            ),
          }
        : {})}
    >
      {all.length === 0 ? (
        <div className="st-blank">
          <NoFollowedRepos />
        </div>
      ) : shown.length === 0 ? (
        <p className="st-row muted">No repository has that name.</p>
      ) : (
        <ul className="st-list" aria-label="How each repository is read">
          {shown.map((r) => (
            <Row key={r.repo} r={r} hooks={hooks} address={address} />
          ))}
        </ul>
      )}
    </Group>
  )
}
