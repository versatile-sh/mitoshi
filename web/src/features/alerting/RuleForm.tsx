import { useState } from 'react'
import { useAppDispatch } from '../../app/hooks'
import { Banner, Button, Dialog, DialogActions, Field, Input, Select, SelectField, TextField } from '../../ui'
import { useSave } from '../settings/useSave'
import { refreshAlerting } from './api'
import { DraftBox } from './Preview'
import { compareLabel, compares, conclusions, draftOf, freeId, numberLabel, ruleErrors, ruleOf } from './rule'
import { ruleNumbers, type RuleNumber, type RuleSpec } from './types'
import './forms.css'

const severities = ['critical', 'high', 'medium', 'low', 'info']

/** A rule in a sheet, a new one or one that exists, with what it would have flagged in the last runs. */
export const RuleForm = ({
  rule,
  taken,
  onClose,
}: {
  rule?: RuleSpec | undefined
  taken: string[]
  onClose: () => void
}) => {
  const dispatch = useAppDispatch()
  const saver = useSave()
  const [d, setDraft] = useState(() => ({ ...draftOf(rule), id: rule?.id ?? freeId(taken) }))
  const [removing, setRemoving] = useState(false)
  const errors = ruleErrors(saver.errors, d.id.trim())
  const spec = ruleOf(d)
  const empty = Object.keys(spec.when).length === 0
  const set = (change: Partial<typeof d>) => setDraft((x) => ({ ...x, ...change }))
  const setNumber = (key: RuleNumber, change: Partial<{ op: string; value: string }>) =>
    setDraft((x) => ({ ...x, numbers: { ...x.numbers, [key]: { ...x.numbers[key], ...change } } }))
  const send = async (value: RuleSpec | null) => {
    if (!(await saver.save({ rules: { [d.id.trim()]: value } }))) return
    void refreshAlerting(dispatch)
    onClose()
  }
  return (
    <Dialog open onClose={onClose} title={rule ? `Rule ${rule.id}` : 'New rule'} size="wide">
      <form
        className="af-form"
        onSubmit={(e) => {
          e.preventDefault()
          void send(spec)
        }}
      >
        {saver.problem ? <Banner tone="danger">{saver.problem.detail || saver.problem.title}</Banner> : null}
        {errors['rule'] ? <Banner tone="danger">{errors['rule']}</Banner> : null}
        <div className="af-grid fill-grid">
          <TextField
            label="Name"
            value={d.title}
            maxLength={120}
            hint="The title of the finding"
            error={errors['title']}
            onChange={(title) => set({ title })}
          />
          <TextField
            mono
            label="Id"
            value={d.id}
            readOnly={rule !== undefined}
            maxLength={32}
            hint="Starts with a capital letter"
            error={errors['id']}
            onChange={(id) => set({ id })}
          />
          <SelectField
            label="Severity"
            value={d.severity}
            options={severities.map((s) => ({ value: s, label: s }))}
            error={errors['severity']}
            onChange={(severity) => set({ severity })}
          />
        </div>
        <fieldset className="af-set">
          <legend>Flag a job or a step when all of this holds</legend>
          <div className="af-grid fill-grid">
            <TextField
              mono
              label="Job name matches"
              value={d.job}
              placeholder="build|deploy"
              hint="A regular expression; empty is any job"
              error={errors['job']}
              onChange={(job) => set({ job })}
            />
            <TextField
              mono
              label="Step name matches"
              value={d.step}
              placeholder="(?i)docker build"
              hint="Set it to look at steps, not at jobs"
              error={errors['step']}
              onChange={(step) => set({ step })}
            />
            <SelectField
              label="It ended as"
              value={d.conclusion}
              options={[
                { value: '', label: 'any result' },
                ...[...new Set([...(d.conclusion ? [d.conclusion] : []), ...conclusions])].map((c) => ({
                  value: c,
                  label: c.replaceAll('_', ' '),
                })),
              ]}
              error={errors['conclusion']}
              onChange={(conclusion) => set({ conclusion })}
            />
            {ruleNumbers.map((k) => {
              const n = d.numbers[k]
              const { label, unit } = numberLabel[k]
              return (
                <Field key={k} label={`${label}, ${unit}`} error={errors[k]}>
                  <Pair
                    label={label}
                    op={n.op}
                    value={n.value}
                    onOp={(op) => setNumber(k, { op })}
                    onValue={(value) => setNumber(k, { value })}
                  />
                </Field>
              )
            })}
          </div>
        </fieldset>
        <TextField
          label="What to do about it"
          value={d.action}
          maxLength={300}
          hint="Shown with the finding; may stay empty"
          error={errors['action']}
          onChange={(action) => set({ action })}
        />
        <section className="af-preview" aria-label="Effect on the last runs">
          {empty ? (
            <p className="fx-line muted">Set a condition to see what it would have flagged.</p>
          ) : (
            <DraftBox draft={{ ...(rule ? { detector: rule.id } : {}), rule: spec }} examples />
          )}
        </section>
        <DialogActions
          aside={
            rule ? (
              <Button
                variant={removing ? 'secondary' : 'ghost'}
                disabled={saver.saving}
                onClick={() => (removing ? void send(null) : setRemoving(true))}
              >
                {removing ? 'Remove it for good' : 'Remove'}
              </Button>
            ) : null
          }
        >
          <Button variant="ghost" onClick={onClose}>
            Cancel
          </Button>
          <Button variant="primary" type="submit" disabled={saver.saving || empty || !spec.title || !spec.id}>
            {saver.saving ? 'Saving' : 'Save rule'}
          </Button>
        </DialogActions>
      </form>
    </Dialog>
  )
}

const Pair = ({
  label,
  op,
  value,
  onOp,
  onValue,
  ...control
}: {
  label: string
  op: string
  value: string
  onOp: (op: string) => void
  onValue: (value: string) => void
}) => (
  <span className="af-pair">
    <Select aria-label={`${label}: comparison`} value={op} onChange={(e) => onOp(e.target.value)}>
      {[...new Set([...compares, op])].map((o) => (
        <option key={o} value={o}>
          {compareLabel[o]}
        </option>
      ))}
    </Select>
    <Input mono inputMode="decimal" value={value} onChange={(e) => onValue(e.target.value)} {...control} />
  </span>
)
