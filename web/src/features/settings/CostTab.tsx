import { useState } from 'react'
import { isNotFound, toProblem } from '../../lib/problem'
import { dateTime } from '../../lib/format'
import {
  Banner,
  Button,
  Cell,
  ErrorState,
  Field,
  Input,
  KeyValueList,
  NoAccess,
  Note,
  Skeleton,
  Table,
  Th,
  capped,
} from '../../ui'
import { useCostPricesQuery, useSaveCostPricesMutation } from './costApi'
import { draftOf, isDirty, isStale, toPut, type CostDoc, type CostDraft } from './costModel'
import { fieldErrors } from './model'

type Saver = {
  save: (put: NonNullable<ReturnType<typeof toPut>['put']>) => void
  saving: boolean
  saved: boolean
  error: unknown
  reload: () => void
}

const Form = ({ doc, saver }: { doc: CostDoc; saver: Saver }) => {
  const [draft, setDraft] = useState<CostDraft>(() => draftOf(doc.prices))
  const built = toPut(doc.version, doc.prices.currency, draft)
  const dirty = isDirty(doc.prices, draft)
  const server = saver.error ? fieldErrors(saver.error) : {}
  const problem = saver.error && Object.keys(server).length === 0 ? toProblem(saver.error) : null
  const stale = problem !== null && isStale(problem.status, problem.detail)
  const shown = built.errors
  const classes = Object.keys(draft.classes).toSorted()
  const setClass = (k: string, patch: Partial<{ multiplier: string; rate: string }>) =>
    setDraft((d) => ({ ...d, classes: { ...d.classes, [k]: { ...d.classes[k]!, ...patch } } }))
  const submit = () => {
    if (built.put !== null) saver.save(built.put)
  }
  return (
    <Cell
      title="Price table"
      span="full"
      size="flow"
      reason="An editable form of every runner class: all its fields must be reachable on the page, with one scroller."
      scroll
      info="Billable minutes are whole minutes times the multiplier; cost is whole minutes times the rate in dollars per minute. Larger runners are billed per minute at their own rate."
      meta={<span className="mono muted">v{doc.version}</span>}
    >
      <form
        className="st-stack"
        onSubmit={(e) => {
          e.preventDefault()
          submit()
        }}
      >
        {stale ? (
          <div className="ai-stale">
            <Banner tone="warn">{problem.detail}</Banner>
            <Button icon="refresh" onClick={saver.reload}>
              Reload the saved table
            </Button>
          </div>
        ) : problem ? (
          <Banner tone="danger">
            {problem.title}
            {problem.detail ? `: ${problem.detail}` : ''}
          </Banner>
        ) : null}
        {server['prices'] ? <Banner tone="danger">{server['prices']}</Banner> : null}
        {doc.persisted ? null : (
          <Banner tone="info" icon="info">
            This server has no settings database, so the table is kept in memory and returns to the list
            prices when it restarts.
          </Banner>
        )}
        <Table className="st-prices" label="Runner class prices" density="tight">
          <thead>
            <tr>
              <th scope="col">Runner class</th>
              <Th num tip="Billable minutes per whole minute of the class.">
                Multiplier
              </Th>
              <Th num tip="US dollars per whole minute, up to six decimals.">
                USD per minute
              </Th>
            </tr>
          </thead>
          <tbody>
            {classes.map((k) => {
              const r = draft.classes[k]!
              return (
                <tr key={k}>
                  <td className="mono">{k}</td>
                  <td className="col-num">
                    <Field hideLabel label={`${k} multiplier`} error={shown[`${k}.multiplier`]}>
                      <Input
                        mono
                        inputMode="numeric"
                        value={r.multiplier}
                        disabled={saver.saving}
                        onChange={(e) => setClass(k, { multiplier: e.target.value })}
                      />
                    </Field>
                  </td>
                  <td className="col-num">
                    <Field hideLabel label={`${k} dollars per minute`} error={shown[`${k}.rate`]}>
                      <Input
                        mono
                        inputMode="decimal"
                        value={r.rate}
                        disabled={saver.saving}
                        onChange={(e) => setClass(k, { rate: e.target.value })}
                      />
                    </Field>
                  </td>
                </tr>
              )
            })}
          </tbody>
        </Table>
        <Field
          label="Self-hosted, dollars per minute"
          hint="Self-hosted minutes are counted apart from the hosted ones. The default is 0."
          error={shown['self']}
        >
          <Input
            mono
            inputMode="decimal"
            value={draft.self}
            disabled={saver.saving}
            onChange={(e) => setDraft((d) => ({ ...d, self: e.target.value }))}
          />
        </Field>
        <div className="st-actions">
          <Button variant="primary" type="submit" disabled={saver.saving || !dirty || built.put === null}>
            {saver.saving ? 'Saving' : 'Save'}
          </Button>
          <Button disabled={saver.saving || !dirty} onClick={() => setDraft(draftOf(doc.prices))}>
            Discard changes
          </Button>
          <Button disabled={saver.saving} onClick={() => setDraft(draftOf(doc.defaults))}>
            Use the list prices
          </Button>
          {saver.saved && !dirty ? (
            <Note icon="check">Saved. The cost page uses it from the next load.</Note>
          ) : null}
        </div>
      </form>
    </Cell>
  )
}

const SAVED_ROWS = 5

const About = ({ doc }: { doc: CostDoc }) => {
  const saved = capped(doc.versions, SAVED_ROWS)
  return (
    <Cell
      title="Defaults and history"
      span="full"
      size="s"
      info="The list prices the table starts from, and who changed it."
    >
      <KeyValueList
        items={[
          {
            key: 'List prices taken',
            value: doc.defaultsAsOf,
            hint: 'GitHub hosted runner list prices, public repository discounts not applied.',
          },
          { key: 'Source', value: doc.defaultsSource },
          { key: 'Unit', value: `${doc.microsPerUnit.toLocaleString('en-US')} micro-dollars to the dollar` },
          {
            key: 'Saved versions',
            value:
              doc.versions.length === 0
                ? 'none yet'
                : saved.rows
                    .map((v) => `v${v.version} by ${v.actor} on ${dateTime(Date.parse(v.createdAt))}`)
                    .join('; ') + (saved.hidden > 0 ? `; ${saved.hidden} older` : ''),
          },
        ]}
      />
    </Cell>
  )
}

/** Admin tab for the CI price table: multipliers and dollars per minute per runner class, the self-hosted rate, the date the list prices were taken and the saved versions. */
export const CostTab = () => {
  const { data, isLoading, isError, error, refetch } = useCostPricesQuery()
  const [save, state] = useSaveCostPricesMutation()
  if (isLoading)
    return (
      <Cell title="Loading" size="s">
        <Skeleton lines={6} />
      </Cell>
    )
  if (isError)
    return isNotFound(error) ? (
      <NoAccess cell="CI prices" what="the CI price table" need="Changing settings" roles="admin" />
    ) : (
      <Cell title="CI prices" size="s">
        <ErrorState error={error} onRetry={() => void refetch()} />
      </Cell>
    )
  if (!data)
    return (
      <Cell title="CI prices" size="s">
        <Note icon="info">This server version does not expose the CI price table.</Note>
      </Cell>
    )
  return (
    <div className="st-stack">
      <Form
        key={`${data.version}:${data.digest}`}
        doc={data}
        saver={{
          save: (put) => void save(put),
          saving: state.isLoading,
          saved: state.isSuccess,
          error: state.error,
          reload: () => {
            state.reset()
            void refetch()
          },
        }}
      />
      <About doc={data} />
    </div>
  )
}
