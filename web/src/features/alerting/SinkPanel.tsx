import type { ReactNode } from 'react'
import { useAppDispatch } from '../../app/hooks'
import { plural } from '../../lib/format'
import { Icon, Input, Textarea } from '../../ui'
import { SinkMark } from '../integrations/Brand'
import { Choice } from '../settings/Choice'
import { draftStore } from '../settings/drafts'
import { SaveBar } from '../settings/SaveBar'
import { NumberBox, Setting, Standing } from '../settings/Setting'
import { Group } from '../settings/Sheet'
import { Ticks } from '../settings/Ticks'
import { useSave } from '../settings/useSave'
import { refreshAlerting } from './api'
import { AsYaml } from './AsYaml'
import { sinkBlurb, sinkLabel } from './derive'
import { Remove } from './Remove'
import { Side } from './Side'
import {
  findingLevels,
  freeName,
  kindGuide,
  kindSecrets,
  secretNote,
  sinkChanges,
  sinkDraft,
  sinkErrors,
  sinkEvents,
  sinkLacks,
  sinkMistakes,
  sinkOf,
  type SinkDraft,
  type SinkSecret,
} from './sink'
import { Trouble } from './SinkFacts'
import { SinkTest } from './SinkTest'
import { sinkKinds, type AlertingEdit, type AlertSink, type Delivery, type OwnSinkKind } from './types'

const NEW = ''

const drafts = draftStore<Record<string, SinkDraft>>({})

const incidents: ReadonlySet<OwnSinkKind> = new Set(['incident_io', 'pagerduty', 'opsgenie'])

const followed = 'A run that somebody follows is told here too, when they choose this sink under Following.'

const kinds = sinkKinds.map((k) => ({ value: k, text: sinkLabel[k], mark: <SinkMark kind={k} /> }))

const levels = findingLevels.map((l) => ({ value: l.value, text: l.text }))

const levelText = (value: string): string => levels.find((l) => l.value === value)?.text ?? value

/** The row where a person starts with a new sink of a kind: where its messages go. */
export const firstRow = (type: OwnSinkKind): string => `sink-${kindSecrets[type][0]?.field ?? 'type'}`

const forget = (key: string): void =>
  drafts.edit((all) => Object.fromEntries(Object.entries(all).filter(([k]) => k !== key)))

/** The kind that the form of a new sink shows now. */
export const useNewKind = (): OwnSinkKind => drafts.use()[NEW]?.type ?? 'slack'

/** The names of the sinks whose form holds a change that is not saved. */
export const useUnsavedSinks = (sinks: readonly AlertSink[]): Set<string> => {
  const all = drafts.use()
  return new Set(
    sinks.flatMap((s) => {
      const typed = all[s.id]
      return typed && sinkChanges(typed, sinkDraft(s)) > 0 ? [s.id] : []
    }),
  )
}

type Edit = (change: Partial<SinkDraft>, box: string) => void

type RowsProps = {
  d: SinkDraft
  was: SinkDraft
  sink: AlertSink | undefined
  edit: AlertingEdit
  errors: Record<string, string>
  set: Edit
}

const Secret = ({ secret, d, was, sink, edit, errors, set }: RowsProps & { secret: SinkSecret }) => {
  const { field, label, help } = secret
  const box = `sink-${field}`
  const typed = d.secrets[field] ?? { env: '', value: '' }
  const saved = was.secrets[field]?.env ?? ''
  const put = (change: Partial<typeof typed>) =>
    set({ secrets: { ...d.secrets, [field]: { ...typed, ...change } } }, field)
  const variables = [...new Set([...(edit.variables ?? []), ...(saved ? [saved] : [])])]
  const guide = field === 'url' && !secret.optional ? kindGuide[d.type] : undefined
  const changed = sink !== undefined && (typed.value.trim() !== '' || typed.env.trim() !== saved)
  return (
    <Setting
      id={box}
      label={label}
      help={
        <>
          {help}
          {guide ? (
            <>
              {' '}
              <a className="goes" href={guide.href} target="_blank" rel="noreferrer noopener">
                {guide.label} <Icon name="external" size={12} />
              </a>
            </>
          ) : null}
        </>
      }
      {...(edit.paste ? { htmlFor: box } : {})}
      aside={
        <Standing
          error={errors[field]}
          was={changed && saved && !edit.paste ? saved : changed ? '' : undefined}
          facts={secretNote(secret, d, sink, edit)}
          onReset={() => put({ value: '', env: saved })}
        />
      }
    >
      {edit.paste ? (
        <Input
          mono
          id={box}
          type="password"
          value={typed.value}
          aria-invalid={errors[field] ? true : undefined}
          onChange={(e) => put({ value: e.target.value })}
        />
      ) : variables.length === 0 ? (
        <span className="st-help">
          None is set. Set one whose name starts with <span className="mono">MITOSHI_SINK_</span> where the
          server runs, then start it again.
        </span>
      ) : (
        <Choice
          label={`${label}: variable`}
          placeholder="Choose a variable"
          value={typed.env}
          options={[
            ...(secret.optional || field === 'secret' ? [{ value: '', text: 'None' }] : []),
            ...variables.map((v) => ({ value: v, text: v })),
          ]}
          searchable={variables.length > 8}
          onSelect={(env) => put({ env })}
        />
      )}
    </Setting>
  )
}

const Where = (p: RowsProps & { test: ReactNode; onType: (type: OwnSinkKind) => void }) => {
  const { d, was, sink, errors, set, test, onType } = p
  return (
    <Group title="Where it sends">
      {sink ? <Trouble s={sink} /> : null}
      <Setting
        id="sink-type"
        label="Kind"
        help={sinkBlurb[d.type]}
        aside={
          <Standing
            error={errors['type']}
            was={sink && d.type !== was.type ? sinkLabel[was.type] : undefined}
            onReset={() => onType(was.type)}
          />
        }
      >
        <Choice
          label="Kind of sink"
          value={d.type}
          options={kinds}
          onSelect={(v) => onType(sinkKinds.find((k) => k === v) ?? 'slack')}
        />
      </Setting>
      {kindSecrets[d.type].map((secret) => (
        <Secret key={`${d.type}-${secret.field}`} secret={secret} {...p} />
      ))}
      {sink ? null : (
        <Setting
          id="sink-name"
          label="Name"
          help="How it is called on this page. It cannot change later."
          htmlFor="sink-name-box"
          aside={<Standing error={errors['name']} />}
        >
          <Input
            id="sink-name-box"
            value={d.name}
            maxLength={40}
            autoCapitalize="none"
            aria-invalid={errors['name'] ? true : undefined}
            onChange={(e) => set({ name: e.target.value }, 'name')}
          />
        </Setting>
      )}
      {test}
    </Group>
  )
}

const When = ({ d, was, sink, errors, set }: RowsProps) => {
  const repos = d.repos.split(/[\s,]+/).filter(Boolean).length
  const events = d.on.length !== was.on.length || d.on.some((e) => !was.on.includes(e))
  return (
    <Group title="When it sends" {...(incidents.has(d.type) ? {} : { note: followed })}>
      <Setting
        id="sink-on"
        label="After a run"
        help="Once for each run and event."
        aside={
          <Standing
            error={errors['on']}
            was={sink && events ? '' : undefined}
            onReset={() => set({ on: was.on }, 'on')}
          />
        }
      >
        <Ticks
          label="Events of a run"
          values={d.on}
          options={sinkEvents.map((e) => ({ value: e.event, label: e.label, hint: e.hint }))}
          onToggle={(event, on) => set({ on: on ? [...d.on, event] : d.on.filter((x) => x !== event) }, 'on')}
        />
      </Setting>
      <Setting
        id="sink-severity"
        label="A finding is raised"
        help="What a rule or a detector says about a run."
        aside={
          <Standing
            was={sink && d.severity !== was.severity ? levelText(was.severity) : undefined}
            onReset={() => set({ severity: was.severity }, 'on')}
          />
        }
      >
        <Choice
          label="Findings to send"
          value={d.severity}
          options={levels}
          onSelect={(severity) => set({ severity }, 'on')}
        />
      </Setting>
      <Setting
        id="sink-flaky"
        label="Flaky browser tests go above"
        help="How many of the newest 50 runs had one. Empty does not send."
        htmlFor="sink-flaky-box"
        aside={
          <Standing
            error={errors['flaky']}
            was={sink && d.flaky.trim() !== was.flaky ? was.flaky && `${was.flaky}%` : undefined}
            onReset={() => set({ flaky: was.flaky }, 'flaky')}
          />
        }
      >
        <NumberBox
          id="sink-flaky-box"
          value={d.flaky}
          unit="% of the runs"
          invalid={Boolean(errors['flaky'])}
          disabled={false}
          onChange={(flaky) => set({ flaky }, 'flaky')}
        />
      </Setting>
      <Setting
        id="sink-repos"
        label="Repositories"
        help="One on each line: owner/name, or owner/* for all of an owner."
        htmlFor="sink-repos-box"
        aside={
          <Standing
            error={errors['repos']}
            was={sink && d.repos.trim() !== was.repos.trim() ? '' : undefined}
            facts={
              repos === 0
                ? 'Empty is every repository of this server.'
                : `Only ${repos === 1 ? 'this one' : plural(repos, 'line')}.`
            }
            onReset={() => set({ repos: was.repos }, 'repos')}
          />
        }
      >
        <Textarea
          mono
          id="sink-repos-box"
          rows={3}
          value={d.repos}
          spellCheck={false}
          aria-invalid={errors['repos'] ? true : undefined}
          onChange={(e) => set({ repos: e.target.value }, 'repos')}
        />
      </Setting>
    </Group>
  )
}

export type SinkPanelProps = {
  /** The sink that is open; none for a new one. */
  sink?: AlertSink | undefined
  edit: AlertingEdit
  taken: readonly string[]
  /** Why this person can save nothing: the form is then there to read, without its foot. */
  locked: string
  last: Delivery | undefined
  /** What the last save did with it, until a test message is sent. */
  saved: 'made' | 'changed' | undefined
  picked: boolean
  /** True when a person asked for this form, so that its first box takes the focus. */
  asked: boolean
  onClose: () => void
  onSaved: (name: string) => void
  onRemoved: () => void
  onSent: () => void
}

/** A sink with everything it is made of in one form, a new one or one that exists: where it sends, when, about what, and a message to try it. */
export const SinkPanel = (props: SinkPanelProps) => {
  const { sink, edit, taken, locked, last, saved, picked, asked, onClose, onSaved, onRemoved, onSent } = props
  const dispatch = useAppDispatch()
  const saver = useSave()
  const key = sink?.id ?? NEW
  const was: SinkDraft = sink ? sinkDraft(sink) : { ...sinkDraft(undefined), name: freeName('slack', taken) }
  const d = drafts.use()[key] ?? was
  const name = d.name.trim()
  const mistakes = sinkMistakes(d, sink ? [] : taken)
  const errors = { ...sinkErrors(saver.errors, name), ...mistakes }
  const lacks = sinkLacks(d, sink, edit)
  const changes = sinkChanges(d, was)
  const wrong = Object.keys(errors).filter((box) => box !== 'sink').length
  const set: Edit = (change, box) => {
    saver.touch(`sinks.${name}`, `sinks.${name}.${box}`)
    drafts.edit((all) => ({ ...all, [key]: { ...(all[key] ?? was), ...change } }))
  }
  const send = async (value: ReturnType<typeof sinkOf> | null) => {
    if (!(await saver.save({ sinks: { [name]: value } }))) return
    await refreshAlerting(dispatch)
    forget(key)
    if (value) onSaved(name)
    else onRemoved()
  }
  const drop = () => {
    forget(key)
    saver.touch(...Object.keys(saver.errors))
    if (!sink) onClose()
  }
  const rows = { d, was, sink, edit, errors, set }
  const problem = saver.problem ? saver.problem.detail || saver.problem.title : errors['sink']
  return (
    <Side
      title={sink ? sink.id : 'New sink'}
      picked={picked}
      locked={locked}
      first={asked ? firstRow(d.type) : saved === 'made' ? 'sink-test' : undefined}
      onClose={onClose}
      onSave={() => {
        if (locked === '' && wrong === 0 && lacks === '') void send(sinkOf(d))
      }}
      foot={
        locked ? null : (
          <SaveBar
            changes={sink ? changes : 0}
            wrong={wrong}
            missing={lacks}
            saving={saver.saving}
            saved={saved === 'made' ? 'Saved. Now send a test message.' : saved ? 'Saved' : ''}
            rest={sink ? 'No changes' : 'Ready to save'}
            fresh={sink === undefined && (asked || changes > 0)}
            {...(problem ? { problem } : {})}
            {...(sink ? {} : { labels: { save: 'Save sink', drop: asked ? 'Cancel' : 'Clear' } })}
            onDiscard={drop}
          />
        )
      }
    >
      <Where
        {...rows}
        test={<SinkTest s={sink} last={last} unsaved={changes > 0} onSent={onSent} />}
        onType={(type) =>
          set(
            { type, ...(!sink && name === freeName(d.type, taken) ? { name: freeName(type, taken) } : {}) },
            'type',
          )
        }
      />
      <When {...rows} />
      {sink ? (
        <Group title="This sink">
          <AsYaml code={sink.yaml} label={`${sink.id} as YAML`} />
          <Remove
            what="sink"
            effect="Nothing is sent to it any more."
            busy={saver.saving}
            onRemove={() => void send(null)}
          />
        </Group>
      ) : null}
    </Side>
  )
}
