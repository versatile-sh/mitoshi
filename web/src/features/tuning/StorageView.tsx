import { useState } from 'react'
import type { PerformanceRoute } from '../../app/performance'
import { href } from '../../app/route'
import { bytes, count, duration, pct, plural } from '../../lib/format'
import { roomFor, useFirstRows } from '../../lib/firstRows'
import { useRoomForLists } from '../../lib/media'
import { RELATIVE_TICK_MS, useNow } from '../../lib/now'
import {
  Badge,
  Cell,
  ClipLink,
  ErrorState,
  Meter,
  RelativeTime,
  RepoName,
  Segmented,
  Skeleton,
  Stat,
  StatGrid,
  Table,
  Td,
  Th,
  capped,
  useFirstLoad,
} from '../../ui'
import { ClipText } from '../fleet/ClipText'
import { ROOM_ROWS } from '../fleet/room'
import { GuidedEmpty, docsAction } from '../onboarding/empty'
import { CsvLink } from '../performance/CsvLink'
import { Evidence } from '../performance/Evidence'
import { Missing } from '../performance/Missing'
import { readsLine, seenJobs, verdict } from '../performance/reads'
import {
  artifactsNote,
  fullness,
  isWithoutStorage,
  nothingToFree,
  paysFirst,
  payText,
  placeOfPay,
  type Artifacts,
  type Caches,
  type StorageReport,
} from './storage'
import { SuggestionItem } from './SuggestionItem'
import { storageCsv, useStorage } from './tuningApi'

type TuningRoute = Extract<PerformanceRoute, { name: 'tuning' }>
type Read = ReturnType<typeof useStorage>

const ROWS = 12
const NONE = <Missing />

const days = (n: number): string =>
  `${n >= 10 ? Math.round(n) : Number(n.toFixed(1))} ${n === 1 ? 'day' : 'days'}`

const UsageTable = ({ data }: { data: StorageReport }) => (
  <Table label="Cache storage by repository" className="tn-usage" density="tight" sticky stack="lines">
    <thead>
      <tr>
        <th scope="col">Repository</th>
        <Th num>Caches</Th>
        <Th num>Size</Th>
        <Th tip="Of the size at which GitHub starts to evict: 10 GB for each repository, unless it was raised.">
          Of the limit
        </Th>
        <th scope="col">State</th>
      </tr>
    </thead>
    <tbody>
      {data.usage.map((u) => {
        const state = fullness(u.usedPct)
        return (
          <tr key={u.repo}>
            <Td className="col-main">
              <ClipLink
                className="dt-name row-link"
                to={href({ name: 'tuning', tab: 'storage', only: u.repo })}
                tip={`The caches and artifacts of ${u.repo}`}
              >
                <RepoName repo={u.repo} />
              </ClipLink>
            </Td>
            <Td className="col-num mono" label="Caches" unit={u.count === 1 ? 'cache' : 'caches'}>
              {count(u.count)}
            </Td>
            <Td className="col-num mono" label="Size">
              {bytes(u.sizeBytes)}
            </Td>
            <Td label="Of the limit" unit="of the limit">
              <span className="tn-used">
                <Meter
                  value={u.usedPct}
                  label={`Cache storage of ${u.repo}`}
                  tone={state.tone === 'ok' ? 'accent' : state.tone}
                />
                <span className="mono">{pct(u.usedPct)}</span>
              </span>
            </Td>
            <Td className={state.tone === 'ok' ? 'col-text is-none' : 'col-text'} label="State">
              {state.tone === 'ok' ? (
                <span className="muted">{state.text}</span>
              ) : (
                <Badge tone={state.tone}>{state.text}</Badge>
              )}
            </Td>
          </tr>
        )
      })}
    </tbody>
  </Table>
)

/** What each repository keeps in caches. */
export const Everyone = ({ storage }: { storage: Read }) => {
  const { data, isLoading, isError, error, refetch, arg } = storage
  const first = useFirstLoad(isLoading, data !== undefined)
  return (
    <Cell
      id="tuning-usage"
      title="Cache storage by repository"
      span="full"
      size="fill"
      info="What each repository keeps in caches. When a repository is full, GitHub removes the caches that were used longest ago, and the jobs that needed them start from nothing."
      data={data?.usage}
      actions={<CsvLink to={storageCsv(arg)} part />}
    >
      {isError && !data ? (
        <ErrorState error={error} onRetry={() => void refetch()} />
      ) : first || !data || (data.usage.length === 0 && data.pending > 0) ? (
        <Skeleton lines={8} />
      ) : data.usage.length === 0 ? (
        <GuidedEmpty
          title="No cache storage could be read"
          why={readsLine(data.usageReads) || 'No repository is followed yet.'}
          action={docsAction('guide/28-tuning.md', 'What the token must read', '#caches')}
        />
      ) : (
        <div className="pf-slot">
          <UsageTable data={data} />
          <p className="pf-note">
            Open a repository to see its keys, its artifacts and what its caches save.
          </p>
          <Evidence lines={[readsLine(data.usageReads)]} />
        </div>
      )}
    </Cell>
  )
}

const Figures = ({ data }: { data: StorageReport | undefined }) => {
  const c = data?.caches ?? null
  const a = data?.artifacts ?? null
  const value = (v: string | null): string => v ?? (data ? 'n/a' : '–')
  const state = c ? fullness(c.usedPct) : null
  return (
    <StatGrid>
      <Stat
        id="tuning-cache-used"
        title="Cache storage"
        info="Against the size at which GitHub starts to evict the caches that were used longest ago."
        value={value(c && pct(c.usedPct))}
        tone={state && state.tone !== 'ok' ? state.tone : 'neutral'}
        sub={
          c
            ? `${bytes(c.sizeBytes)} of ${bytes(c.limitBytes)}${c.limitKnown ? '' : ', the usual limit'}`
            : ' '
        }
        {...(c ? { gauge: c.usedPct } : {})}
      />
      <Stat
        id="tuning-cache-unused"
        title="Never restored"
        info="Caches older than a day that no run has used since they were saved."
        value={value(c && bytes(c.neverUsedBytes))}
        sub={c ? `${c.neverUsed} of ${plural(c.listed, 'cache')}` : ' '}
      />
      <Stat
        id="tuning-cache-life"
        title="A cache lives"
        info="How long a cache stays at the present pace: until the storage is full, and 7 days without use at most."
        value={value(c && c.lifeDays !== null ? days(c.lifeDays) : null)}
        sub={c ? `${bytes(c.perDayBytes)} saved each day` : ' '}
      />
      <Stat
        id="tuning-artifacts-size"
        title="Artifacts"
        info="The artifacts that have not expired, as far as they were listed. They settle at the size they take in the end, when every day adds as much as the days that were listed."
        value={value(a && bytes(a.sizeBytes))}
        sub={a ? artifactsNote(a) : ' '}
      />
    </StatGrid>
  )
}

const Unread = ({ what, reason }: { what: string; reason: string }) => (
  <GuidedEmpty
    title={`The ${what} could not be read`}
    why={reason}
    action={docsAction('guide/28-tuning.md', 'What the token must read', '#caches')}
  />
)

type Kept = 'caches' | 'artifacts'

const abouts: Record<Kept, string> = {
  caches:
    'Keys that differ only in their hash are one row. Never restored counts the caches older than a day that no run has used since they were saved.',
  artifacts:
    'Names that differ only in a number or a hash are one row. Settles at is what they take in the end, when every day adds as much as the days that were listed.',
}

const nameOfRow = (f: { name: string }): string => f.name

const CacheRows = ({ caches: c }: { caches: Caches }) => {
  const now = useNow(RELATIVE_TICK_MS)
  const { rows, waiting } = useFirstRows(c.families, nameOfRow)
  if (rows.length === 0)
    return (
      <GuidedEmpty
        title="This repository keeps no cache"
        why="A cache appears here once a job has saved one."
      />
    )
  return (
    <div className="pf-slot">
      <Table label="Caches by key" className="tn-caches pf-snug" density="tight" sticky stack="lines">
        <thead>
          <tr>
            <th scope="col">Key</th>
            <Th num>Caches</Th>
            <Th num>Size</Th>
            <Th num>Never restored</Th>
            <Th num>Last used</Th>
          </tr>
        </thead>
        <tbody style={roomFor(waiting)}>
          {rows.map((f) => (
            <tr key={f.name}>
              <Td className="col-main">
                <ClipText
                  className="dt-name mono"
                  tip={`${f.name}, on ${plural(f.refs, 'branch', 'branches')}`}
                >
                  {f.name}
                </ClipText>
              </Td>
              <Td className="col-num mono" label="Caches" unit={f.entries === 1 ? 'cache' : 'caches'}>
                {count(f.entries)}
              </Td>
              <Td className="col-num col-lead mono" label="Size">
                {bytes(f.sizeBytes)}
              </Td>
              <Td
                className={f.neverUsed > 0 ? 'col-num mono' : 'col-num mono is-none'}
                label="Never restored"
                unit="never restored"
              >
                {f.neverUsed > 0 ? `${count(f.neverUsed)}, ${bytes(f.neverUsedBytes)}` : '0'}
              </Td>
              <Td className="col-num" label="Last used" unit="since the last use">
                <RelativeTime at={f.lastUsedAt} now={now} short />
              </Td>
            </tr>
          ))}
        </tbody>
      </Table>
      {c.copies > 0 ? (
        <p className="pf-note">
          {plural(c.copies, 'cache holds', 'caches hold')} a key that another branch saved too:{' '}
          {bytes(c.copiesBytes)}.
        </p>
      ) : null}
      {c.whole ? null : (
        <p className="pf-note">
          The {count(c.listed)} caches that were used last, of {count(c.count)}.
        </p>
      )}
    </div>
  )
}

const ArtifactRows = ({ artifacts: a }: { artifacts: Artifacts }) => {
  const { rows, waiting } = useFirstRows(a.families, nameOfRow)
  if (rows.length === 0)
    return (
      <GuidedEmpty
        title="This repository keeps no artifact"
        why="An artifact appears here once a job has uploaded one, until it expires."
      />
    )
  return (
    <div className="pf-slot">
      <Table label="Artifacts by name" className="tn-artifacts pf-snug" density="tight" sticky stack="lines">
        <thead>
          <tr>
            <th scope="col">Name</th>
            <Th num>Files</Th>
            <Th num>Size</Th>
            <Th num>Kept for</Th>
            <Th num>Settles at</Th>
          </tr>
        </thead>
        <tbody style={roomFor(waiting)}>
          {rows.map((f) => (
            <tr key={f.name}>
              <Td className="col-main">
                <ClipText
                  className="dt-name mono"
                  tip={`${f.name}, the largest ${bytes(f.largestBytes)}, ${bytes(f.perDayBytes)} a day`}
                >
                  {f.name}
                </ClipText>
              </Td>
              <Td className="col-num mono" label="Files" unit={f.entries === 1 ? 'file' : 'files'}>
                {count(f.entries)}
              </Td>
              <Td className="col-num col-lead mono" label="Size">
                {bytes(f.sizeBytes)}
              </Td>
              <Td className="col-num mono" label="Kept for" unit="kept">
                {days(f.retentionDays)}
              </Td>
              <Td className="col-num mono" label="Settles at" unit="in the end">
                {bytes(f.keptBytes)}
              </Td>
            </tr>
          ))}
        </tbody>
      </Table>
      {a.whole ? null : (
        <p className="pf-note">
          The newest {count(a.listed)} artifacts, of {count(a.count)}.
        </p>
      )}
    </div>
  )
}

type PanelProps = { data: StorageReport; size: 'fill' | 'grow' }

const KeptPanel = ({ data, size, storage }: PanelProps & { storage: Read }) => {
  const [kind, setKind] = useState<Kept>('caches')
  const { caches, artifacts } = data
  const reason = kind === 'caches' ? data.cachesReason : data.artifactsReason
  return (
    <Cell
      id="tuning-kept"
      title="What is kept"
      size={size}
      info={abouts[kind]}
      data={kind === 'caches' ? caches?.families : artifacts?.families}
      actions={
        <>
          <Segmented
            label="What is kept"
            value={kind}
            options={[
              { value: 'caches' as const, label: caches ? `Caches ${count(caches.count)}` : 'Caches' },
              {
                value: 'artifacts' as const,
                label: artifacts ? `Artifacts ${count(artifacts.count)}` : 'Artifacts',
              },
            ]}
            onChange={setKind}
          />
          <CsvLink to={storageCsv(storage.arg, kind === 'artifacts' ? kind : undefined)} part />
        </>
      }
    >
      {kind === 'caches' && caches ? (
        <CacheRows caches={caches} />
      ) : kind === 'artifacts' && artifacts ? (
        <ArtifactRows artifacts={artifacts} />
      ) : reason ? (
        <Unread what={kind} reason={reason} />
      ) : (
        <Skeleton lines={8} />
      )}
    </Cell>
  )
}

/** Whether the caches of the jobs give back more time than they take. */
export const PaysPanel = ({ data, size }: PanelProps) => {
  const { rows, hidden } = capped(paysFirst(data.pays), ROWS)
  const untold = data.pays.filter((p) => p.netS === null).length
  return (
    <Cell
      id="tuning-cache-pays"
      title="Does the cache pay"
      size={size}
      info="What a job spends to restore and save its caches, against how much faster its installs are when the cache was there. Only the steps that do nothing else but restore or save are timed."
      data={data.pays}
    >
      {rows.length === 0 && data.pending > 0 ? (
        <Skeleton lines={5} />
      ) : rows.length === 0 ? (
        <GuidedEmpty
          {...verdict(
            'No job restores a cache in a step of its own',
            'The cache of a setup action works inside its step, so its time cannot be told apart. A step with actions/cache is measured here.',
            seenJobs(data.coverage),
          )}
        />
      ) : (
        <div className="pf-slot">
          <Table
            label="What the caches cost and save"
            className="tn-pays pf-snug"
            density="tight"
            sticky
            stack="lines"
          >
            <thead>
              <tr>
                <th scope="col">Job</th>
                <Th num>Restore</Th>
                <Th num>Save</Th>
                <Th num tip="How often the installs were as fast as with a cache.">
                  Hits
                </Th>
                <Th num tip="What the cache saves a job on average, less what it costs.">
                  Net
                </Th>
                <th scope="col">Verdict</th>
              </tr>
            </thead>
            <tbody>
              {rows.map((p) => {
                const v = payText(p)
                return (
                  <tr key={`${p.workflow}/${p.job}/${p.runner}`}>
                    <Td className="col-main">
                      <span className="pf-pair">
                        <ClipText className="dt-name">{p.job}</ClipText>
                        <span className="pf-sub clip">{placeOfPay(p, data.pays)}</span>
                      </span>
                    </Td>
                    <Td className="col-num mono" label="Restore" unit="to restore">
                      {duration(p.restoreS)}
                    </Td>
                    <Td className="col-num mono" label="Save" unit="to save">
                      {duration(p.saveS)}
                    </Td>
                    <Td
                      className={p.hitPct === null ? 'col-num mono is-none' : 'col-num mono'}
                      label="Hits"
                      unit="hits"
                    >
                      {p.hitPct === null ? NONE : pct(p.hitPct)}
                    </Td>
                    <Td
                      className={p.netS === null ? 'col-num mono is-none' : 'col-num mono'}
                      label="Net"
                      unit="net"
                    >
                      {p.netS === null ? NONE : `${p.netS < 0 ? '−' : ''}${duration(Math.abs(p.netS))}`}
                    </Td>
                    <Td className="col-lead" label="Verdict">
                      {p.withS === null || p.withoutS === null ? (
                        <span className="muted">{v.text}</span>
                      ) : (
                        <Badge
                          tone={v.tone}
                          title={`Installs take ${duration(p.withS)} with the cache and ${duration(p.withoutS)} without it, over ${plural(p.jobs, 'job')}.`}
                        >
                          {v.text}
                        </Badge>
                      )}
                    </Td>
                  </tr>
                )
              })}
            </tbody>
          </Table>
          {hidden > 0 ? (
            <p className="pf-note">
              The first {ROWS} of {plural(data.pays.length, 'job')}.
            </p>
          ) : null}
          {untold > 0 ? (
            <p className="pf-note">
              {untold === 1 ? 'One job is' : `${count(untold)} jobs are`} not known:{' '}
              {untold === 1 ? 'its' : 'their'} runs do not show both a hit and a miss, so nobody can tell what
              the cache saves.
            </p>
          ) : null}
        </div>
      )}
    </Cell>
  )
}

/** The changes that free storage, or why none is listed. */
export const StorageChanges = ({ data, size }: PanelProps) => (
  <Cell
    id="tuning-storage-next"
    title="What to change"
    size={size}
    info="Changes to the workflow files that free storage. Nothing is changed for you."
    data={data.suggestions}
  >
    {data.suggestions.length === 0 && data.pending > 0 ? (
      <Skeleton lines={5} />
    ) : data.suggestions.length === 0 ? (
      <GuidedEmpty {...nothingToFree(data)} />
    ) : (
      <div className="tn-changes">
        <ol className="open-list">
          {data.suggestions.map((s) => (
            <SuggestionItem key={s.id} s={s} within={s} />
          ))}
        </ol>
      </div>
    )}
  </Cell>
)

const One = ({ repo, storage }: { repo: string; storage: Read }) => {
  const { isError, error, refetch } = storage
  const room = useRoomForLists(ROOM_ROWS)
  const size = room ? 'fill' : 'grow'
  const data = storage.data?.repo === repo ? storage.data : undefined
  if (isError && !data)
    return (
      <Cell id="tuning-kept" title="What is kept" span="full" size="fill">
        <ErrorState error={error} repo={repo} onRetry={() => void refetch()} />
      </Cell>
    )
  return (
    <div className="fill-host">
      <Figures data={data} />
      {data ? (
        <div className={`panel-frame tn-storage${room ? '' : ' is-whole'}`}>
          <KeptPanel data={data} size={size} storage={storage} />
          {isWithoutStorage(data) ? null : <StorageChanges data={data} size={size} />}
          <PaysPanel data={data} size={size} />
        </div>
      ) : (
        <Cell id="tuning-kept" title="What is kept" span="full" size="fill">
          <Skeleton lines={8} />
        </Cell>
      )}
    </div>
  )
}

/** How close each repository is to losing caches and, for the one that was chosen, its keys, its artifacts, whether its caches pay and what to change. */
export const StorageView = ({ route }: { route: TuningRoute }) => {
  const storage = useStorage(route.only)
  return route.only ? <One repo={route.only} storage={storage} /> : <Everyone storage={storage} />
}
