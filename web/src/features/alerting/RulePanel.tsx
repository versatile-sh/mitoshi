import type { ReactNode } from 'react'
import { useAppDispatch } from '../../app/hooks'
import { Input, Textarea } from '../../ui'
import { Choice } from '../settings/Choice'
import { keyedDrafts } from '../settings/drafts'
import { SaveBar } from '../settings/SaveBar'
import { NumberBox, Setting, Standing } from '../settings/Setting'
import { Group } from '../settings/Sheet'
import { useChange, useSave } from '../settings/useSave'
import { refreshAlerting } from './api'
import { AsYaml } from './AsYaml'
import { Remove } from './Remove'
import {
  compareLabel,
  compares,
  draftOf,
  endingOptions,
  endingText,
  newRule,
  numberLabel,
  ruleChanges,
  ruleErrors,
  ruleLacks,
  ruleMistakes,
  ruleOf,
  severities,
  severityText,
  type RuleDraft,
} from './rule'
import { Side } from './Side'
import { FlaggedRuns, TriedBand } from './TriedRuns'
import { ruleNumbers, type AlertRule, type RuleNumber, type RuleSpec } from './types'
import { useTried } from './useTried'

const NEW = ''

/** The row of a new rule that takes the focus. */
export const FIRST_ROW = 'rule-title'

const drafts = keyedDrafts<RuleDraft>()

/** The ids of the rules whose form holds a change that is not saved. */
export const useUnsavedRules = (rules: readonly AlertRule[]): Set<string> => {
  const all = drafts.use()
  return new Set(
    rules.flatMap((r) => {
      const typed = all[r.id]
      return typed && r.rule && ruleChanges(typed, draftOf(r.rule)).length > 0 ? [r.id] : []
    }),
  )
}

type RowsProps = {
  d: RuleDraft
  /** The saved one; none for a new rule. */
  was: RuleDraft | undefined
  errors: Record<string, string>
  set: (change: Partial<RuleDraft>, box: string) => void
}

type PlainBox = 'title' | 'action' | 'job' | 'step' | 'conclusion' | 'severity'

const state = ({ d, was, errors, set }: RowsProps, box: PlainBox, show = (value: string) => value) => (
  <Standing
    error={errors[box]}
    was={was && d[box].trim() !== was[box].trim() ? show(was[box]) : undefined}
    onReset={() => was && set({ [box]: was[box] }, box)}
  />
)

const Finding = (p: RowsProps) => {
  const { d, was, errors, set } = p
  return (
    <Group title="The finding">
      <Setting
        id={FIRST_ROW}
        label="Name"
        help="The title of the finding."
        htmlFor="rule-title-box"
        aside={state(p, 'title')}
      >
        <Input
          id="rule-title-box"
          value={d.title}
          maxLength={120}
          aria-invalid={errors['title'] ? true : undefined}
          onChange={(e) => set({ title: e.target.value }, 'title')}
        />
      </Setting>
      <Setting id="rule-severity" label="Severity" aside={state(p, 'severity', severityText)}>
        <Choice
          label="Severity"
          value={d.severity}
          options={severities.map((s) => ({ value: s, text: severityText(s) }))}
          onSelect={(severity) => set({ severity }, 'severity')}
        />
      </Setting>
      <Setting
        id="rule-action"
        label="What to do about it"
        help="Shown with the finding. It may stay empty."
        htmlFor="rule-action-box"
        aside={state(p, 'action', () => '')}
      >
        <Textarea
          id="rule-action-box"
          rows={2}
          value={d.action}
          maxLength={300}
          aria-invalid={errors['action'] ? true : undefined}
          onChange={(e) => set({ action: e.target.value }, 'action')}
        />
      </Setting>
      {was ? null : (
        <Setting
          id="rule-id"
          label="Id"
          help="How the file and a finding name it. It cannot change later."
          htmlFor="rule-id-box"
          aside={<Standing error={errors['id']} />}
        >
          <Input
            mono
            id="rule-id-box"
            value={d.id}
            maxLength={32}
            spellCheck={false}
            aria-invalid={errors['id'] ? true : undefined}
            onChange={(e) => set({ id: e.target.value }, 'id')}
          />
        </Setting>
      )}
    </Group>
  )
}

const Pattern = ({
  box,
  label,
  help,
  placeholder,
  ...p
}: RowsProps & { box: 'job' | 'step'; label: string; help: string; placeholder: string }) => (
  <Setting
    id={`rule-${box}`}
    label={label}
    help={help}
    htmlFor={`rule-${box}-box`}
    aside={state(p, box, (value) => value || 'empty')}
  >
    <Input
      mono
      id={`rule-${box}-box`}
      value={p.d[box]}
      placeholder={placeholder}
      autoCapitalize="none"
      spellCheck={false}
      aria-invalid={p.errors[box] ? true : undefined}
      onChange={(e) => p.set({ [box]: e.target.value }, box)}
    />
  </Setting>
)

const compared = ({ op, value }: { op: string; value: string }): string =>
  value.trim() === '' ? 'empty' : `${compareLabel[op] ?? op} ${value.trim()}`

const Compared = ({ k, d, was, errors, set }: RowsProps & { k: RuleNumber }) => {
  const n = d.numbers[k]
  const { label, unit, help } = numberLabel[k]
  const put = (change: Partial<typeof n>) => set({ numbers: { ...d.numbers, [k]: { ...n, ...change } } }, k)
  const saved = was?.numbers[k]
  return (
    <Setting
      id={`rule-${k}`}
      label={label}
      help={help}
      htmlFor={`rule-${k}-box`}
      aside={
        <Standing
          error={errors[k]}
          was={saved && compared(saved) !== compared(n) ? compared(saved) : undefined}
          onReset={() => saved && put(saved)}
        />
      }
    >
      <span className="al-op">
        <Choice
          label={`${label}: comparison`}
          value={n.op}
          options={[...new Set([...compares, n.op])].map((op) => ({
            value: op,
            text: compareLabel[op] ?? op,
          }))}
          onSelect={(op) => put({ op })}
        />
      </span>
      <NumberBox
        id={`rule-${k}-box`}
        value={n.value}
        unit={unit}
        step="any"
        invalid={Boolean(errors[k])}
        onChange={(value) => put({ value })}
      />
    </Setting>
  )
}

const When = (p: RowsProps) => (
  <Group
    title="When it is raised"
    note="For a job or a step of which all of this holds. A box left empty is not looked at."
  >
    <Pattern
      {...p}
      box="job"
      label="Name of the job"
      help="A part of the name is enough. A regular expression works too."
      placeholder="build|deploy"
    />
    <Pattern
      {...p}
      box="step"
      label="Name of the step"
      help="A part of the name is enough. With it the rule looks at steps, without it at jobs."
      placeholder="(?i)docker build"
    />
    <Setting
      id="rule-conclusion"
      label="How it ended"
      aside={state(p, 'conclusion', (value) => endingText(value) || 'in any way')}
    >
      <Choice
        label="How it ended"
        value={p.d.conclusion}
        options={endingOptions(p.d.conclusion)}
        onSelect={(conclusion) => p.set({ conclusion }, 'conclusion')}
      />
    </Setting>
    {ruleNumbers.map((k) => (
      <Compared key={k} k={k} {...p} />
    ))}
  </Group>
)

const sameWhen = (a: RuleSpec, b: RuleSpec): boolean => JSON.stringify(a.when) === JSON.stringify(b.when)

export type RulePanelProps = {
  /** The rule that is open; none for a new one. */
  rule?: AlertRule | undefined
  taken: string[]
  /** Why this person can save nothing: the form is then there to read, without its foot. */
  locked: string
  /** What the last save did with it. */
  saved: 'made' | 'changed' | undefined
  picked: boolean
  /** True when a person asked for this form, so that its first box takes the focus. */
  asked: boolean
  onClose: () => void
  onSaved: (id: string) => void
  onRemoved: () => void
}

/** A rule of this server as one form, a new one or one that exists: the finding it raises, when, and what it would say about the last runs while it is typed. */
export const RulePanel = (props: RulePanelProps): ReactNode => {
  const { rule, taken, locked, saved, picked, asked, onClose, onSaved, onRemoved } = props
  const dispatch = useAppDispatch()
  const saver = useSave()
  const change = useChange()
  const key = rule?.id ?? NEW
  const was = rule?.rule ? draftOf(rule.rule) : undefined
  const start = was ?? newRule(taken)
  const typed = drafts.use()[key] ?? start
  const d = rule ? { ...typed, id: rule.id } : typed
  const spec = ruleOf(d)
  const blank = Object.keys(spec.when).length === 0
  const moved = !was || !sameWhen(spec, ruleOf(was))
  const mistakes = ruleMistakes(d, rule ? [] : taken)
  const trying = useTried(
    key,
    moved && !blank
      ? { ...(rule ? { detector: rule.id } : {}), rule: { title: '', severity: '', when: spec.when } }
      : null,
    {
      instead: blank ? 'Set a condition to see what it would have flagged' : '',
      wrong: ruleNumbers.some((k) => mistakes[k] !== undefined),
    },
  )
  const id = d.id.trim()
  const errors = {
    ...ruleErrors(trying.errors, 'rule'),
    ...ruleErrors(saver.errors, `rules.${id}`),
    ...mistakes,
  }
  const lacks = ruleLacks(d)
  const changes = ruleChanges(d, start).length
  const wrong = Object.keys(errors).filter((box) => box !== 'rule' && box !== 'when').length
  const problem = saver.problem || errors['rule'] || errors['when']
  const set: RowsProps['set'] = (put, box) => {
    const field = box === 'job' || box === 'step' ? `${box}_name` : box
    saver.touch(`rules.${id}`, `rules.${id}.${field}`, `rules.${id}.when`)
    drafts.edit(key, (now) => ({ ...(now ?? start), ...put }))
  }
  const save = async () => {
    const done = drafts.send(key)
    if (!(await saver.save({ rules: { [id]: spec } }))) return
    await refreshAlerting(dispatch)
    done(id)
    onSaved(id)
  }
  const remove = async () => {
    const refusal = await change({ rules: { [id]: null } })
    if (refusal !== '') return refusal
    await refreshAlerting(dispatch)
    drafts.drop(key)
    onRemoved()
    return ''
  }
  const drop = () => {
    drafts.drop(key)
    saver.touch(...Object.keys(saver.errors))
    if (!rule) onClose()
  }
  const rows: RowsProps = { d, was, errors, set }
  return (
    <Side
      title={rule ? rule.title : 'New rule'}
      sub={rule ? <span className="mono">{rule.id}</span> : null}
      picked={picked}
      locked={locked}
      first={asked || saved === 'made' ? FIRST_ROW : undefined}
      onClose={onClose}
      onSave={() => {
        if (locked === '' && wrong === 0 && lacks === '') void save()
      }}
      foot={
        locked ? null : (
          <>
            <TriedBand {...trying} />
            <SaveBar
              changes={rule ? changes : 0}
              wrong={wrong}
              missing={lacks}
              saving={saver.saving}
              saved={saved ? 'Saved' : ''}
              rest={rule ? 'No changes' : 'Ready to save'}
              fresh={!rule}
              {...(problem ? { problem } : {})}
              {...(rule ? {} : { labels: { save: 'Save rule', drop: 'Cancel' } })}
              onDiscard={drop}
            />
          </>
        )
      }
    >
      <Finding {...rows} />
      <When {...rows} />
      <FlaggedRuns tried={trying.tried} />
      {rule ? (
        <Group title="This rule">
          <AsYaml code={rule.yaml} label={`${rule.id} as YAML`} />
          <Remove
            what="rule"
            effect="Its findings go away, also from the runs that are already here."
            onRemove={remove}
          />
        </Group>
      ) : null}
    </Side>
  )
}
