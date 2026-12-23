import { useState } from 'react'
import type { PerformanceRoute } from '../../app/performance'
import { href } from '../../app/route'
import { bytes, duration, pct, plural } from '../../lib/format'
import { useNow } from '../../lib/now'
import {
  Badge,
  Cell,
  ClipLink,
  ErrorState,
  Meter,
  RelativeTime,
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
import { GuidedEmpty, docsAction } from '../onboarding/empty'
import { CsvLink } from '../performance/CsvLink'
import { Evidence } from '../performance/Evidence'
import { readsLine } from '../performance/reads'
import { fullness, payText, type StorageReport } from './storage'
import { SuggestionItem } from './SuggestionItem'
import { storageCsv, useStorage } from './tuningApi'

type TuningRoute = Extract<PerformanceRoute, { name: 'tuning' }>
type Read = ReturnType<typeof useStorage>

const ROWS = 12
const NONE = <span className="muted">n/a</span>

const days = (n: number): string =>
  `${n >= 10 ? Math.round(n) : Number(n.toFixed(1))} ${n === 1 ? 'day' : 'days'}`

const UsageTable = ({ data }: { data: StorageReport }) => (
  <Table label="Cache storage by repository" className="tn-usage" density="tight" sticky stack>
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
                {u.repo}
              </ClipLink>
            </Td>
            <Td className="col-num mono" label="Caches">
              {u.count}
            </Td>
            <Td className="col-num mono" label="Size">
              {bytes(u.sizeBytes)}
            </Td>
            <Td label="Of the limit">
              <span className="tn-used">
                <Meter
                  value={u.usedPct}
                  label={`Cache storage of ${u.repo}`}
                  tone={state.tone === 'ok' ? 'accent' : state.tone}
                />
                <span className="mono">{pct(u.usedPct)}</span>
              </span>
            </Td>
            <Td className="col-text" label="State">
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
          action={docsAction('guide/28-tuning.md', 'What the token must read', '#caches-and-storage')}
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
        info="The artifacts that have not expired, as far as they were listed."
        value={value(a && bytes(a.sizeBytes))}
        sub={a ? `${plural(a.listed, 'artifact')}${a.whole ? '' : ` of ${a.count}, the newest`}` : ' '}
      />
    </StatGrid>
  )
}

const Unread = ({ what, reason }: { what: string; reason: string }) => (
  <GuidedEmpty
    title={`The ${what} could not be read`}
    why={reason}
    action={docsAction('guide/28-tuning.md', 'What the token must read', '#caches-and-storage')}
  />
)

const CachesPanel = ({ data, storage }: { data: StorageReport; storage: Read }) => {
  const now = useNow(60_000)
  const c = data.caches
  const { rows, hidden } = capped(c?.families ?? [], ROWS)
  return (
    <Cell
      id="tuning-caches"
      title="Caches by key"
      size="flow"
      reason="The keys are capped at 12 rows, so the panel is as tall as its rows and none is cut off."
      info="Keys that differ only in their hash are one row. Never restored counts the caches older than a day that no run has used since they were saved."
      data={c?.families}
      actions={<CsvLink to={storageCsv(storage.arg)} part />}
    >
      {!c ? (
        data.cachesReason ? (
          <Unread what="caches" reason={data.cachesReason} />
        ) : (
          <Skeleton lines={5} />
        )
      ) : rows.length === 0 ? (
        <GuidedEmpty
          title="This repository keeps no cache"
          why="A cache appears here once a job has saved one."
        />
      ) : (
        <div className="pf-slot">
          <Table label="Caches by key" className="tn-caches pf-snug" density="tight" sticky stack>
            <thead>
              <tr>
                <th scope="col">Key</th>
                <Th num>Caches</Th>
                <Th num>Size</Th>
                <Th num>Never restored</Th>
                <Th num>Last used</Th>
              </tr>
            </thead>
            <tbody>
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
                  <Td className="col-num mono" label="Caches">
                    {f.entries}
                  </Td>
                  <Td className="col-num mono" label="Size">
                    {bytes(f.sizeBytes)}
                  </Td>
                  <Td className="col-num mono" label="Never restored">
                    {f.neverUsed > 0 ? `${f.neverUsed}, ${bytes(f.neverUsedBytes)}` : '0'}
                  </Td>
                  <Td className="col-num" label="Last used">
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
          {hidden > 0 || !c.whole ? (
            <p className="pf-note">
              {hidden > 0 ? `The first ${ROWS} of ${plural(c.families.length, 'key')}. ` : ''}
              {c.whole ? '' : `The ${c.listed} caches that were used last, of ${c.count}.`}
            </p>
          ) : null}
        </div>
      )}
    </Cell>
  )
}

const ArtifactsPanel = ({ data, storage }: { data: StorageReport; storage: Read }) => {
  const a = data.artifacts
  const { rows, hidden } = capped(a?.families ?? [], ROWS)
  return (
    <Cell
      id="tuning-artifacts"
      title="Artifacts by name"
      size="flow"
      reason="The names are capped at 12 rows, so the panel is as tall as its rows and none is cut off."
      info="Names that differ only in a number or a hash are one row. Settles at is what they take in the end, when every day adds as much as the days that were listed."
      data={a?.families}
      actions={<CsvLink to={storageCsv(storage.arg, 'artifacts')} part />}
    >
      {!a ? (
        data.artifactsReason ? (
          <Unread what="artifacts" reason={data.artifactsReason} />
        ) : (
          <Skeleton lines={5} />
        )
      ) : rows.length === 0 ? (
        <GuidedEmpty
          title="This repository keeps no artifact"
          why="An artifact appears here once a job has uploaded one, until it expires."
        />
      ) : (
        <div className="pf-slot">
          <Table label="Artifacts by name" className="tn-artifacts pf-snug" density="tight" sticky stack>
            <thead>
              <tr>
                <th scope="col">Name</th>
                <Th num>Files</Th>
                <Th num>Size</Th>
                <Th num>Kept for</Th>
                <Th num>Settles at</Th>
              </tr>
            </thead>
            <tbody>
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
                  <Td className="col-num mono" label="Files">
                    {f.entries}
                  </Td>
                  <Td className="col-num mono" label="Size">
                    {bytes(f.sizeBytes)}
                  </Td>
                  <Td className="col-num mono" label="Kept for">
                    {days(f.retentionDays)}
                  </Td>
                  <Td className="col-num mono" label="Settles at">
                    {bytes(f.keptBytes)}
                  </Td>
                </tr>
              ))}
            </tbody>
          </Table>
          {hidden > 0 || !a.whole ? (
            <p className="pf-note">
              {hidden > 0 ? `The first ${ROWS} of ${plural(a.families.length, 'name')}. ` : ''}
              {a.whole ? '' : `The newest ${a.listed} artifacts, of ${a.count}.`}
            </p>
          ) : null}
        </div>
      )}
    </Cell>
  )
}

const PaysPanel = ({ data }: { data: StorageReport }) => {
  const { rows, hidden } = capped(data.pays, ROWS)
  return (
    <Cell
      id="tuning-cache-pays"
      title="Does the cache pay"
      size="grow"
      info="What a job spends to restore and save its caches, against how much faster its installs are when the cache was there. Only the steps that do nothing else but restore or save are timed."
      data={data.pays}
    >
      {rows.length === 0 && data.pending > 0 ? (
        <Skeleton lines={5} />
      ) : rows.length === 0 ? (
        <GuidedEmpty
          title="No job restores a cache in a step of its own"
          why="The cache of a setup action works inside its step, so its time cannot be told apart. A step with actions/cache is measured here."
        />
      ) : (
        <div className="pf-slot">
          <Table
            label="What the caches cost and save"
            className="tn-pays pf-snug"
            density="tight"
            sticky
            stack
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
                  <tr key={`${p.workflow}/${p.job}`}>
                    <Td className="col-main">
                      <span className="pf-name">
                        <ClipText className="dt-name">{p.job}</ClipText>
                        <span className="pf-sub clip">{p.workflow}</span>
                      </span>
                    </Td>
                    <Td className="col-num mono" label="Restore">
                      {duration(p.restoreS)}
                    </Td>
                    <Td className="col-num mono" label="Save">
                      {duration(p.saveS)}
                    </Td>
                    <Td className="col-num mono" label="Hits">
                      {p.hitPct === null ? NONE : pct(p.hitPct)}
                    </Td>
                    <Td className="col-num mono" label="Net">
                      {p.netS === null ? NONE : `${p.netS < 0 ? '−' : ''}${duration(Math.abs(p.netS))}`}
                    </Td>
                    <Td label="Verdict">
                      <Badge
                        tone={v.tone}
                        {...(p.netS === null
                          ? {
                              title:
                                'Its runs do not show both a hit and a miss, so what it saves cannot be told.',
                            }
                          : p.withS !== null && p.withoutS !== null
                            ? {
                                title: `Installs take ${duration(p.withS)} with the cache and ${duration(p.withoutS)} without it, over ${plural(p.jobs, 'job')}.`,
                              }
                            : {})}
                      >
                        {v.text}
                      </Badge>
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
        </div>
      )}
    </Cell>
  )
}

const StorageChanges = ({ data }: { data: StorageReport }) => {
  const [open, setOpen] = useState<string | null>(null)
  return (
    <Cell
      id="tuning-storage-next"
      title="What to change"
      size="grow"
      info="Changes to the workflow files that free storage. Nothing is changed for you."
      data={data.suggestions}
    >
      {data.suggestions.length === 0 && data.pending > 0 ? (
        <Skeleton lines={5} />
      ) : data.suggestions.length === 0 ? (
        <GuidedEmpty
          title="No storage is worth freeing"
          why="A change is listed when it frees at least 100 MB of artifacts, or 200 MB of caches that no run restored."
        />
      ) : (
        <ol className="tn-list">
          {data.suggestions.map((s) => (
            <SuggestionItem
              key={s.id}
              s={s}
              open={open === s.id}
              onToggle={() => setOpen(open === s.id ? null : s.id)}
            />
          ))}
        </ol>
      )}
    </Cell>
  )
}

const One = ({ repo, storage }: { repo: string; storage: Read }) => {
  const { isError, error, refetch } = storage
  const data = storage.data?.repo === repo ? storage.data : undefined
  if (isError && !data)
    return (
      <Cell id="tuning-caches" title="Caches by key" span="full" size="fill">
        <ErrorState error={error} onRetry={() => void refetch()} />
      </Cell>
    )
  return (
    <>
      <Figures data={data} />
      {data ? (
        <>
          <div className="pf-grid is-tables">
            <CachesPanel data={data} storage={storage} />
            <ArtifactsPanel data={data} storage={storage} />
          </div>
          <div className="pf-grid is-tables fill-last">
            <PaysPanel data={data} />
            <StorageChanges data={data} />
          </div>
        </>
      ) : (
        <Cell id="tuning-caches" title="Caches by key" span="full" size="fill">
          <Skeleton lines={8} />
        </Cell>
      )}
    </>
  )
}

/** How close each repository is to losing caches and, for the one that was chosen, its keys, its artifacts, whether its caches pay and what to change. */
export const StorageView = ({ route }: { route: TuningRoute }) => {
  const storage = useStorage(route.only)
  return route.only ? <One repo={route.only} storage={storage} /> : <Everyone storage={storage} />
}
