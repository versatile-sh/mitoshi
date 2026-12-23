import { dateTime } from '../../lib/format'
import { isNotFound, toProblem } from '../../lib/problem'
import { safeHref } from '../../lib/safeHref'
import { Button, Input } from '../../ui'
import { useCostPricesQuery, useSaveCostPricesMutation } from './costApi'
import { changedPrices, dollarsOf, draftOf, isStale, toPut, type CostDoc, type CostDraft } from './costModel'
import { draftStore } from './drafts'
import { useLock } from './lock'
import { fieldErrors } from './model'
import { Notice } from './Notice'
import { SaveBar } from './SaveBar'
import { Fact, NumberBox, Setting, Standing } from './Setting'
import { Group, Sheet } from './Sheet'

const SAVED_ROWS = 5

const byCores = new Intl.Collator('en', { numeric: true })

const drafts = draftStore<CostDraft | null>(null)

const className: Record<string, string> = {
  linux: 'Linux',
  windows: 'Windows',
  macos: 'macOS',
  'linux-arm': 'Linux on Arm',
  'macos-large': 'macOS, large',
  'macos-xl': 'macOS, extra large',
}

/** The name of a runner class as a person says it; a larger runner says its cores. */
export const runnerClassName = (key: string): string => {
  const cores = /^(linux|windows)(-arm)?-(\d+)-cores$/.exec(key)
  if (cores) return `${className[`${cores[1]}${cores[2] ?? ''}`] ?? cores[1]}, ${cores[3]} cores`
  return className[key] ?? key
}

type Saver = { saving: boolean; saved: boolean; error: unknown; reload: () => void }

const Prices = ({
  doc,
  draft,
  errors,
  disabled,
}: {
  doc: CostDoc
  draft: CostDraft
  errors: Record<string, string>
  disabled: boolean
}) => {
  const saved = draftOf(doc.prices)
  const listed = draftOf(doc.defaults)
  const keys = Object.keys(draft.classes).toSorted(byCores.compare)
  const set = (k: string, patch: Partial<{ multiplier: string; rate: string }>) =>
    drafts.edit((d) => {
      const from = d ?? draft
      return { ...from, classes: { ...from.classes, [k]: { ...from.classes[k]!, ...patch } } }
    })
  return (
    <Group
      id="prices"
      title="GitHub runners"
      note="The multiplier counts minutes against the free ones of your plan; the price is what a minute costs after them."
    >
      <div className="st-row is-dense st-heads" aria-hidden>
        <span>Runner</span>
        <span className="st-price">
          <span>Multiplier</span>
          <span>USD per minute</span>
        </span>
        <span className="st-aside">GitHub list price</span>
      </div>
      {keys.map((k) => {
        const row = draft.classes[k]!
        const was = saved.classes[k]
        const list = listed.classes[k]
        const moved =
          was !== undefined && (was.multiplier !== row.multiplier.trim() || was.rate !== row.rate.trim())
        const error = errors[`${k}.multiplier`] ?? errors[`${k}.rate`]
        const name = runnerClassName(k)
        return (
          <Setting
            key={k}
            id={`price-${k}`}
            label={name}
            dense
            aside={
              <Standing
                error={error}
                was={moved ? `${was.multiplier} × $${was.rate}` : undefined}
                facts={
                  list ? (
                    <>
                      <span className="st-word">List price </span>
                      {list.multiplier} × ${list.rate}
                    </>
                  ) : null
                }
                backLabel="Use the list price"
                custom={list !== undefined && (list.multiplier !== row.multiplier || list.rate !== row.rate)}
                disabled={disabled}
                onReset={() => {
                  const back = moved ? was : list
                  if (back) set(k, back)
                }}
              />
            }
          >
            <span className="st-price">
              <Input
                mono
                aria-label={`${name}, multiplier`}
                inputMode="numeric"
                value={row.multiplier}
                disabled={disabled}
                aria-invalid={errors[`${k}.multiplier`] ? true : undefined}
                onChange={(e) => set(k, { multiplier: e.target.value })}
              />
              <Input
                mono
                aria-label={`${name}, dollars per minute`}
                inputMode="decimal"
                value={row.rate}
                disabled={disabled}
                aria-invalid={errors[`${k}.rate`] ? true : undefined}
                onChange={(e) => set(k, { rate: e.target.value })}
              />
            </span>
          </Setting>
        )
      })}
    </Group>
  )
}

const Own = ({
  doc,
  draft,
  error,
  disabled,
}: {
  doc: CostDoc
  draft: CostDraft
  error: string | undefined
  disabled: boolean
}) => {
  const was = dollarsOf(doc.prices.selfHostedRateMicros)
  const usual = dollarsOf(doc.defaults.selfHostedRateMicros)
  const moved = draft.self.trim() !== was
  const set = (self: string) => drafts.edit((d) => ({ ...(d ?? draft), self }))
  return (
    <Group title="Your own runners">
      <Setting
        id="self-hosted"
        label="Self-hosted runner"
        help="GitHub charges nothing for them; put here what a minute costs you."
        htmlFor="price-self"
        aside={
          <Standing
            error={error}
            was={moved ? `$${was}` : undefined}
            facts={`Default $${usual}`}
            custom={draft.self.trim() !== usual}
            disabled={disabled}
            onReset={() => set(moved ? was : usual)}
          />
        }
      >
        <NumberBox
          id="price-self"
          value={draft.self}
          unit="USD per minute"
          step="any"
          invalid={error !== undefined}
          disabled={disabled}
          onChange={set}
        />
      </Setting>
    </Group>
  )
}

const PriceSource = ({ source }: { source: string }) =>
  source.startsWith('https://') ? (
    <a className="goes" href={safeHref(source)} target="_blank" rel="noreferrer noopener">
      From the price page of GitHub
    </a>
  ) : (
    source
  )

const Source = ({ doc, draft, disabled }: { doc: CostDoc; draft: CostDraft; disabled: boolean }) => {
  const same = changedPrices(doc.defaults, draft) === 0
  return (
    <Group title="Where they come from">
      <Setting
        id="price-source"
        label="GitHub list prices"
        help={
          <>
            <PriceSource source={doc.defaultsSource} />, taken on {doc.defaultsAsOf}. The discount for public
            repositories is not applied.
          </>
        }
        aside={same ? 'The table above has them.' : 'They replace the table above; then Save.'}
      >
        <Button disabled={disabled || same} onClick={() => drafts.edit(() => draftOf(doc.defaults))}>
          Use the list prices
        </Button>
      </Setting>
      <Fact
        label="Saved tables"
        help={
          doc.persisted
            ? 'Who changed the prices, the latest first.'
            : 'This server keeps the table in memory only.'
        }
        note={doc.persisted ? '' : 'It goes back to the list prices when the server restarts.'}
      >
        {doc.versions.length === 0 ? (
          'None yet. The list prices are in use.'
        ) : (
          <ul className="st-lines">
            {doc.versions.slice(0, SAVED_ROWS).map((v) => (
              <li key={v.version}>
                {v.actor}, {dateTime(Date.parse(v.createdAt))}
              </li>
            ))}
            {doc.versions.length > SAVED_ROWS ? (
              <li className="muted">{doc.versions.length - SAVED_ROWS} older</li>
            ) : null}
          </ul>
        )}
      </Fact>
    </Group>
  )
}

/** The price table of one loaded document; what is typed waits for Save. */
export const CostTable = ({
  doc,
  saver,
  onSave,
}: {
  doc: CostDoc
  saver: Saver
  onSave: (put: NonNullable<ReturnType<typeof toPut>['put']>) => void
}) => {
  const locked = useLock()
  const draft = drafts.use() ?? draftOf(doc.prices)
  const built = toPut(doc.version, doc.prices.currency, draft)
  const server = saver.error ? fieldErrors(saver.error) : {}
  const problem = saver.error && Object.keys(server).length === 0 ? toProblem(saver.error) : null
  const stale = problem !== null && isStale(problem.status, problem.detail)
  const wrong = Object.keys(built.errors).length
  const changes = changedPrices(doc.prices, draft)
  const disabled = locked !== '' || saver.saving
  const said = problem ? problem.detail || problem.title : (server['prices'] ?? '')
  return (
    <Sheet
      tab="cost"
      locked={locked}
      onSave={() => {
        if (built.put !== null && changes > 0) onSave(built.put)
      }}
      foot={
        <SaveBar
          changes={changes}
          wrong={wrong}
          saving={saver.saving}
          {...(saver.saved ? { saved: 'Saved. The cost pages use it from now on.' } : {})}
          {...(said ? { problem: said } : {})}
          onDiscard={drafts.clear}
          {...(stale ? { more: <Button onClick={saver.reload}>Load the saved table</Button> } : {})}
        />
      }
    >
      <Prices doc={doc} draft={draft} errors={built.errors} disabled={disabled} />
      <Own doc={doc} draft={draft} error={built.errors['self']} disabled={disabled} />
      <Source doc={doc} draft={draft} disabled={disabled} />
    </Sheet>
  )
}

/** The price of a runner minute: multiplier and dollars of every GitHub runner, the price of a self-hosted one, and where the numbers come from. */
export const CostTab = () => {
  const { data, isLoading, isError, error, refetch } = useCostPricesQuery()
  const [save, state] = useSaveCostPricesMutation()
  if (isLoading) return <Notice tab="cost" loading />
  if (isError)
    return isNotFound(error) ? (
      <Notice
        tab="cost"
        title="Only an administrator sees the prices"
        why="Ask an administrator of this server for the admin role, or for the change you need."
      />
    ) : (
      <Notice tab="cost" error={error} onRetry={() => void refetch()} />
    )
  if (!data)
    return (
      <Notice
        tab="cost"
        title="No price table"
        why="This version of the server has none. Update it to change the prices here."
      />
    )
  return (
    <CostTable
      doc={data}
      saver={{
        saving: state.isLoading,
        saved: state.isSuccess,
        error: state.error,
        reload: () => {
          state.reset()
          drafts.clear()
          void refetch()
        },
      }}
      onSave={(put) => {
        void save(put).then((res) => {
          if (!('error' in res)) drafts.clear()
        })
      }}
    />
  )
}
