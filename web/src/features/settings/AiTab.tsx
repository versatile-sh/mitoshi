import { useState } from 'react'
import { toProblem } from '../../lib/problem'
import { LOCAL_ORG } from '../../lib/workspace'
import {
  Badge,
  Banner,
  Button,
  Cell,
  ErrorState,
  Field,
  NoAccess,
  Note,
  SelectField,
  Segmented,
  Skeleton,
  Switch,
} from '../../ui'
import { useActiveOrg } from '../workspace/org'
import { useAdminAiQuery, useSaveAdminAiMutation } from './aiApi'
import {
  classCopy,
  dataClasses,
  draftOf,
  isDirty,
  isStale,
  microUsd,
  modelAfterSwitch,
  modelsOf,
  reachesAll,
  tenantParam,
  toPut,
  type AiAudit,
  type AiPut,
  type AiDoc,
  type AiDraft,
  type DataClass,
} from './aiModel'
import { fieldErrors } from './model'
import { KeyValueList } from './KeyValue'

const localityLook = (locality: string): { tone: 'warn' | 'ok' | 'neutral'; label: string } =>
  locality === 'private'
    ? { tone: 'ok', label: 'Private: prompts stay in the operator network' }
    : locality === 'external'
      ? { tone: 'warn', label: 'External: prompts leave the operator network' }
      : { tone: 'neutral', label: locality || 'Unknown locality' }

const OperatorCell = ({ doc }: { doc: AiDoc }) => {
  const { operator } = doc
  return (
    <Cell
      title="Operator"
      info="Set in the server configuration and read only here. It is the ceiling every organization stays under."
      meta={
        <Badge tone={operator.enabled ? 'ok' : 'neutral'}>
          {operator.enabled ? 'Assistant on' : 'Assistant off'}
        </Badge>
      }
    >
      <div className="st-stack">
        {operator.enabled ? null : (
          <Banner tone="info" icon="info">
            The operator has not turned the assistant on in the server configuration, so no organization can
            use it yet.
          </Banner>
        )}
        <ul className="ai-providers">
          {operator.providers.length === 0 ? (
            <li className="muted">No provider is configured.</li>
          ) : (
            operator.providers.map((p) => {
              const look = localityLook(p.locality)
              return (
                <li key={p.id} className="ai-provider">
                  <span className="ai-provider-name mono">{p.id}</span>
                  <Badge tone={look.tone} title={look.label}>
                    {p.locality || 'unknown'}
                  </Badge>
                  <span className="ai-provider-models muted">{p.models.join(', ')}</span>
                </li>
              )
            })
          )}
        </ul>
        <KeyValueList
          items={[
            {
              key: 'Default model',
              value:
                operator.defaultModel === ''
                  ? 'none'
                  : `${operator.defaultProvider} / ${operator.defaultModel}`,
            },
            { key: 'Budget per user, per day', value: microUsd(operator.userDayMicroUsd) },
            { key: 'Budget per organization, per day', value: microUsd(operator.tenantDayMicroUsd) },
            {
              key: 'Tool calls per answer',
              value: String(operator.maxToolCalls),
              hint: 'After this many the answer stops with a note.',
            },
            { key: 'Seconds per answer', value: String(operator.turnSeconds) },
            { key: 'Tokens per answer', value: String(operator.maxTurnTokens) },
            { key: 'Questions per minute', value: String(operator.requestsPerMinute) },
            { key: 'Answers at once', value: String(operator.activeTurns) },
          ]}
        />
      </div>
    </Cell>
  )
}

const auditOptions: { value: AiAudit; label: string }[] = [
  { value: 'digest', label: 'Digest only' },
  { value: 'full', label: 'Redacted text' },
]

type Saver = {
  save: (put: AiPut) => void
  saving: boolean
  saved: boolean
  error: unknown
  reload: () => void
}

const OrgForm = ({ doc, saver }: { doc: AiDoc; saver: Saver }) => {
  const [draft, setDraft] = useState<AiDraft>(() => draftOf(doc.setting))
  const { operator } = doc
  const put = toPut(doc.version, draft)
  const dirty = isDirty(doc, draft)
  const errors = saver.error ? fieldErrors(saver.error) : {}
  const problem = saver.error && Object.keys(errors).length === 0 ? toProblem(saver.error) : null
  const stale = problem !== null && isStale(problem.status, problem.detail)
  const locked = !operator.enabled || saver.saving
  const placeError = errors['provider'] ?? errors['model']
  const all = reachesAll(operator, draft.provider)
  const set = (patch: Partial<AiDraft>) => setDraft((d) => ({ ...d, ...patch }))
  const providerOptions = [
    { value: '', label: 'Choose a provider' },
    ...operator.providers.map((p) => ({ value: p.id, label: p.id })),
  ]
  const modelOptions = [
    { value: '', label: 'Choose a model' },
    ...modelsOf(operator, draft.provider).map((m) => ({ value: m, label: m })),
  ]
  const toggleClass = (c: DataClass, on: boolean) =>
    set({ classes: on ? [...draft.classes, c] : draft.classes.filter((x) => x !== c) })
  const submit = () => {
    if (put !== null) saver.save(put)
  }
  return (
    <Cell
      title={doc.tenant === '' ? 'This organization' : doc.tenant}
      info="Whether this organization may use the assistant, with which model, what data it may see and how long conversations are kept."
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
              Reload the saved setting
            </Button>
          </div>
        ) : problem ? (
          <Banner tone="danger">
            {problem.title}
            {problem.detail ? `: ${problem.detail}` : ''}
          </Banner>
        ) : null}
        <fieldset className="ai-fields" disabled={locked}>
          <Switch
            label="Allow the assistant for this organization"
            checked={draft.enabled}
            onChange={(enabled) => set({ enabled })}
          />
          <div className="st-grid2">
            <SelectField
              label="Provider"
              value={draft.provider}
              options={providerOptions}
              onChange={(provider) =>
                set({ provider, model: modelAfterSwitch(operator, provider, draft.model) })
              }
            />
            <SelectField
              label="Model"
              value={draft.model}
              options={modelOptions}
              onChange={(model) => set({ model })}
            />
          </div>
          {placeError ? (
            <p className="field-error" role="alert">
              {placeError}
            </p>
          ) : null}
          <fieldset className="ai-classes">
            <legend className="field-label">Data the assistant may send to an external provider</legend>
            {dataClasses.map((c) => (
              <div key={c} className="ai-class">
                <Switch
                  label={classCopy[c].label}
                  checked={all || draft.classes.includes(c)}
                  onChange={(on) => !all && toggleClass(c, on)}
                />
                <span className="ai-class-hint muted">{classCopy[c].hint}</span>
              </div>
            ))}
            {all ? (
              <Note icon="info">
                A private provider keeps prompts in the operator network, so it receives every class.
              </Note>
            ) : null}
            {errors['classes'] ? (
              <p className="field-error" role="alert">
                {errors['classes']}
              </p>
            ) : null}
          </fieldset>
          <div className="st-grid2">
            <Field
              label="Budget per user, per day (USD)"
              hint={`Empty uses the operator budget of ${microUsd(operator.userDayMicroUsd)}. It can only be lower.`}
              error={errors['budgets.user_day_micro_usd']}
            >
              <input
                className="field-input mono"
                inputMode="decimal"
                value={draft.userUsd}
                disabled={locked}
                onChange={(e) => set({ userUsd: e.target.value })}
              />
            </Field>
            <Field
              label="Budget for the organization, per day (USD)"
              hint={`Empty uses the operator budget of ${microUsd(operator.tenantDayMicroUsd)}.`}
              error={errors['budgets.tenant_day_micro_usd']}
            >
              <input
                className="field-input mono"
                inputMode="decimal"
                value={draft.tenantUsd}
                disabled={locked}
                onChange={(e) => set({ tenantUsd: e.target.value })}
              />
            </Field>
            <Field
              label="Keep conversations, days"
              hint={`1 to ${doc.retentionMax}, default ${doc.retentionDefault}.`}
              error={errors['retention_days']}
            >
              <input
                className="field-input mono"
                inputMode="numeric"
                value={draft.retention}
                disabled={locked}
                onChange={(e) => set({ retention: e.target.value })}
              />
            </Field>
          </div>
          <Segmented
            label="What the audit log keeps of a conversation"
            value={draft.audit}
            options={auditOptions}
            onChange={(audit) => set({ audit })}
          />
          {errors['audit_content'] ? (
            <p className="field-error" role="alert">
              {errors['audit_content']}
            </p>
          ) : null}
        </fieldset>
        <div className="st-actions">
          <Button variant="primary" type="submit" disabled={locked || !dirty || put === null}>
            {saver.saving ? 'Saving' : 'Save'}
          </Button>
          <Button disabled={locked || !dirty} onClick={() => setDraft(draftOf(doc.setting))}>
            Discard changes
          </Button>
          {saver.saved && !dirty ? <Note icon="check">Saved. It applies to the next question.</Note> : null}
        </div>
      </form>
    </Cell>
  )
}

/** Settings of the AI assistant: the operator's ceiling, read only, and this organization's own opt-in, model, data classes, budgets and retention. */
export const AiTab = () => {
  const org = useActiveOrg()
  const tenant = tenantParam(org, LOCAL_ORG)
  const { data, isLoading, isError, error, refetch } = useAdminAiQuery({ tenant })
  const [save, state] = useSaveAdminAiMutation()
  if (isLoading)
    return (
      <Cell title="Loading">
        <Skeleton lines={6} />
      </Cell>
    )
  if (isError)
    return toProblem(error).status === 404 ? (
      <NoAccess cell="Assistant" what="the assistant settings" need="Managing the assistant" roles="admin" />
    ) : (
      <Cell title="Assistant">
        <ErrorState error={error} onRetry={() => void refetch()} />
      </Cell>
    )
  if (!data)
    return (
      <Cell title="Assistant">
        <Note icon="info">This server version does not expose the assistant settings.</Note>
      </Cell>
    )
  return (
    <div className="st-cols">
      <OperatorCell doc={data} />
      <OrgForm
        key={`${data.tenant}:${data.version}`}
        doc={data}
        saver={{
          save: (put) => void save({ tenant, put }),
          saving: state.isLoading,
          saved: state.isSuccess,
          error: state.error,
          reload: () => {
            state.reset()
            void refetch()
          },
        }}
      />
    </div>
  )
}
