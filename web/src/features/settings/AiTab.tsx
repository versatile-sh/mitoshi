import { microUsd, plural } from '../../lib/format'
import { isNotFound, toProblem } from '../../lib/problem'
import { LOCAL_ORG } from '../../lib/workspace'
import { Button, Input, Segmented } from '../../ui'
import { useActiveOrg } from '../workspace/org'
import { useAdminAiQuery, useSaveAdminAiMutation } from './aiApi'
import {
  changedFields,
  classCopy,
  dataClasses,
  draftErrors,
  draftOf,
  isStale,
  localityText,
  modelChoice,
  modelChoices,
  reachesAll,
  tenantParam,
  toPut,
  type AiAudit,
  type AiDoc,
  type AiDraft,
  type AiPut,
} from './aiModel'
import { Choice } from './Choice'
import { draftStore } from './drafts'
import { fieldErrors } from './model'
import { Notice } from './Notice'
import { SaveBar } from './SaveBar'
import { Fact, NumberBox, Setting, Standing } from './Setting'
import { Group, Sheet } from './Sheet'
import { Ticks } from './Ticks'

const OPERATOR_OFF =
  'The server has no assistant yet. Its operator turns it on under ai in the configuration file.'

const auditOptions: { value: AiAudit; label: string }[] = [
  { value: 'digest', label: 'A fingerprint' },
  { value: 'full', label: 'Redacted text' },
]

const drafts = draftStore<Record<string, AiDraft>>({})

const dropDraft = (tenant: string): void =>
  drafts.edit((all) => Object.fromEntries(Object.entries(all).filter(([t]) => t !== tenant)))

type Saver = {
  save: (put: AiPut) => void
  saving: boolean
  saved: boolean
  error: unknown
  reload: () => void
}

type PartProps = {
  doc: AiDoc
  draft: AiDraft
  moved: readonly string[]
  errors: Partial<Record<string, string>>
  busy: boolean
  set: (patch: Partial<AiDraft>) => void
}

const Errors = ({ text }: { text: string | undefined }) =>
  text ? (
    <span className="field-error" role="alert">
      {text}
    </span>
  ) : null

const Use = ({ doc, draft, errors, busy, set }: PartProps) => {
  const provider = doc.operator.providers.find((p) => p.id === draft.provider)
  return (
    <Group title={doc.tenant ? `Use in ${doc.tenant}` : 'Use'}>
      <Setting
        id="ai-allow"
        label="People may ask the assistant"
        help="It answers from the runs that each person may already see."
      >
        <label className="st-tick">
          <input
            type="checkbox"
            checked={draft.enabled}
            disabled={busy}
            onChange={(e) => set({ enabled: e.target.checked })}
          />
          <span>Allow it in this organization</span>
        </label>
      </Setting>
      <Setting
        id="ai-model"
        label="Model"
        help="The one that answers. The operator of the server chooses the list."
        opens
        aside={
          errors['model'] ? (
            <Errors text={errors['model']} />
          ) : provider ? (
            localityText(provider.locality)
          ) : null
        }
      >
        <Choice
          label="Model"
          placeholder="Choose a model"
          value={modelChoice(draft.provider, draft.model)}
          options={modelChoices(doc.operator)}
          onSelect={(v) => {
            const option = modelChoices(doc.operator).find((o) => o.value === v)
            if (option) set({ provider: option.provider, model: option.model })
          }}
        />
      </Setting>
    </Group>
  )
}

const Sees = ({ doc, draft, errors, busy, set }: PartProps) => {
  const all = reachesAll(doc.operator, draft.provider)
  return (
    <Group title="What it may see">
      <Setting
        id="ai-data"
        label="Data sent with a question"
        help={
          all
            ? 'The model runs in the network of this server, so it receives everything.'
            : 'The model runs outside your network. Leave out what may not go there.'
        }
        aside={<Errors text={errors['classes']} />}
      >
        <Ticks
          label="Data sent with a question"
          options={dataClasses.map((c) => ({ value: c, ...classCopy[c] }))}
          values={all ? dataClasses : draft.classes}
          disabled={all || busy}
          onToggle={(c, on) =>
            set({ classes: on ? [...draft.classes, c] : draft.classes.filter((x) => x !== c) })
          }
        />
      </Setting>
    </Group>
  )
}

const Limits = ({ doc, draft, moved, errors, busy, set }: PartProps) => {
  const saved = draftOf(doc.setting)
  const money = (id: string, key: 'userUsd' | 'tenantUsd', label: string, ceiling: number, help: string) => (
    <Setting
      id={id}
      label={label}
      help={help}
      htmlFor={`${id}-box`}
      aside={
        <Standing
          error={errors[key]}
          was={moved.includes(key) ? (saved[key] ? `$${saved[key]}` : 'the budget of the server') : undefined}
          facts={`At most ${microUsd(ceiling)}, the budget of the server`}
          backLabel="Use the budget of the server"
          custom={saved[key] !== ''}
          disabled={busy}
          onReset={() => set({ [key]: moved.includes(key) ? saved[key] : '' })}
        />
      }
    >
      <span className="st-num">
        <Input
          mono
          id={`${id}-box`}
          inputMode="decimal"
          value={draft[key]}
          placeholder={String(ceiling / 1_000_000)}
          disabled={busy}
          aria-invalid={errors[key] ? true : undefined}
          onChange={(e) => set({ [key]: e.target.value })}
        />
        <span className="st-unit">USD a day</span>
      </span>
    </Setting>
  )
  return (
    <Group title="Limits">
      {money(
        'ai-budget',
        'userUsd',
        'Budget of each person',
        doc.operator.userDayMicroUsd,
        'After it, the assistant waits until the next day.',
      )}
      {money(
        'ai-budget-org',
        'tenantUsd',
        'Budget of the organization',
        doc.operator.tenantDayMicroUsd,
        'For all its people together.',
      )}
      <Setting
        id="ai-keep"
        label="Keep conversations for"
        help="Then they are deleted."
        htmlFor="ai-keep-box"
        aside={
          <Standing
            error={errors['retention']}
            was={moved.includes('retention') ? saved.retention : undefined}
            facts={`Default ${doc.retentionDefault}, at most ${doc.retentionMax}`}
            custom={saved.retention !== String(doc.retentionDefault)}
            disabled={busy}
            onReset={() =>
              set({ retention: moved.includes('retention') ? saved.retention : String(doc.retentionDefault) })
            }
          />
        }
      >
        <NumberBox
          id="ai-keep-box"
          value={draft.retention}
          unit="days"
          invalid={Boolean(errors['retention'])}
          disabled={busy}
          onChange={(retention) => set({ retention })}
        />
      </Setting>
      <Setting
        id="ai-audit"
        label="What the audit log keeps"
        help="A fingerprint proves that a conversation took place without its words."
        aside={<Errors text={errors['audit']} />}
      >
        <Segmented<AiAudit>
          label="What the audit log keeps"
          value={draft.audit}
          options={auditOptions}
          onChange={(audit) => set({ audit })}
        />
      </Setting>
    </Group>
  )
}

const Operator = ({ doc }: { doc: AiDoc }) => {
  const { operator } = doc
  return (
    <Group
      title="Set by the operator"
      note="In the configuration file of the server, for every organization."
    >
      <Fact label="Models offered">
        {operator.providers.length === 0 ? (
          'None'
        ) : (
          <ul className="st-lines">
            {operator.providers.map((p) => (
              <li key={p.id}>
                <span className="mono">{p.id}</span>: <span className="mono">{p.models.join(', ')}</span>{' '}
                <span className="muted">{localityText(p.locality)}</span>
              </li>
            ))}
          </ul>
        )}
      </Fact>
      <Fact label="One answer may use" help="Past any of them the answer stops and says so.">
        {plural(operator.maxToolCalls, 'look-up')}, {plural(operator.turnSeconds, 'second')} and{' '}
        {operator.maxTurnTokens.toLocaleString('en-US')} tokens
      </Fact>
      <Fact label="One person may ask">
        {plural(operator.requestsPerMinute, 'question')} a minute, {operator.activeTurns} at once
      </Fact>
    </Group>
  )
}

const serverErrors: Record<string, keyof AiDraft> = {
  provider: 'model',
  model: 'model',
  classes: 'classes',
  'budgets.user_day_micro_usd': 'userUsd',
  'budgets.tenant_day_micro_usd': 'tenantUsd',
  retention_days: 'retention',
  audit_content: 'audit',
}

/** The setting of one organization; what is chosen waits for Save. */
export const AiForm = ({ doc, saver }: { doc: AiDoc; saver: Saver }) => {
  const draft = drafts.use()[doc.tenant] ?? draftOf(doc.setting)
  const moved = changedFields(doc, draft)
  const wrong = draftErrors(doc, draft)
  const refused = saver.error ? fieldErrors(saver.error) : {}
  const problem = saver.error && Object.keys(refused).length === 0 ? toProblem(saver.error) : null
  const stale = problem !== null && isStale(problem.status, problem.detail)
  const locked = doc.operator.enabled ? '' : OPERATOR_OFF
  const part: PartProps = {
    doc,
    draft,
    moved,
    busy: saver.saving,
    errors: {
      ...Object.fromEntries(
        Object.entries(refused).map(([field, text]) => [serverErrors[field] ?? field, text]),
      ),
      ...wrong,
    },
    set: (patch) => drafts.edit((all) => ({ ...all, [doc.tenant]: { ...draft, ...patch } })),
  }
  return (
    <Sheet
      tab="ai"
      locked={locked}
      onSave={() => {
        const put = toPut(doc.version, draft)
        if (put && moved.length > 0 && Object.keys(wrong).length === 0) saver.save(put)
      }}
      {...(locked
        ? {}
        : {
            foot: (
              <SaveBar
                changes={moved.length}
                wrong={moved.length > 0 ? Object.keys(wrong).length : 0}
                saving={saver.saving}
                {...(saver.saved ? { saved: 'Saved. The next question uses it.' } : {})}
                {...(problem ? { problem: problem.detail || problem.title } : {})}
                onDiscard={() => dropDraft(doc.tenant)}
                {...(stale ? { more: <Button onClick={saver.reload}>Load the saved setting</Button> } : {})}
              />
            ),
          })}
    >
      <Use {...part} />
      <Sees {...part} />
      <Limits {...part} />
      <Operator doc={doc} />
    </Sheet>
  )
}

/** Settings of the assistant: whether this organization uses it, with which model, what it may see and what it may cost; the operator's own limits are read only. */
export const AiTab = () => {
  const org = useActiveOrg()
  const tenant = tenantParam(org, LOCAL_ORG)
  const { data, isLoading, isError, error, refetch } = useAdminAiQuery({ tenant })
  const [save, state] = useSaveAdminAiMutation()
  if (isLoading) return <Notice tab="ai" loading />
  if (isError && isNotFound(error))
    return (
      <Notice
        tab="ai"
        title="Only an administrator of the organization can open this"
        why="Ask an administrator for the admin role, or for the change you need."
      />
    )
  if (isError) return <Notice tab="ai" error={error} onRetry={() => void refetch()} />
  if (!data)
    return (
      <Notice
        tab="ai"
        title="The assistant is not available"
        why="This version of the server has none. Update it to use the assistant."
      />
    )
  const drop = () => dropDraft(data.tenant)
  return (
    <AiForm
      doc={data}
      saver={{
        save: (put) => {
          void save({ tenant, put }).then((res) => {
            if (!('error' in res)) drop()
          })
        },
        saving: state.isLoading,
        saved: state.isSuccess,
        error: state.error,
        reload: () => {
          state.reset()
          drop()
          void refetch()
        },
      }}
    />
  )
}
