import { useState } from 'react'
import { useAppDispatch } from '../../app/hooks'
import {
  Banner,
  Button,
  Dialog,
  DialogActions,
  Field,
  Input,
  SelectField,
  Textarea,
  TextField,
} from '../../ui'
import { useSave } from '../settings/useSave'
import { refreshAlerting } from './api'
import { sinkLabel } from './derive'
import { freeName, kindSecrets, sinkDraft, sinkErrors, sinkEvents, sinkOf } from './sink'
import { sinkKinds, type AlertingEdit, type AlertSink, type OwnSinkKind, type SecretField } from './types'
import './forms.css'

const severities = ['critical', 'high', 'medium', 'low', 'info']

const placeOf = (s: AlertSink | undefined, field: SecretField): string => {
  const at = s?.[field]
  if (at?.env) return `Read from ${at.env}`
  if (at?.file) return at.kept ? 'Kept by this server' : `Read from ${at.file}`
  return ''
}

/** A sink in a sheet, a new one or one that exists: when it sends, about what, and where its secrets are. */
export const SinkForm = ({
  sink,
  edit,
  taken,
  onClose,
}: {
  sink?: AlertSink | undefined
  edit: AlertingEdit
  taken: string[]
  onClose: () => void
}) => {
  const dispatch = useAppDispatch()
  const saver = useSave()
  const [d, setDraft] = useState(() => {
    const from = sinkDraft(sink)
    return { ...from, name: from.name || freeName(from.type, taken) }
  })
  const [removing, setRemoving] = useState(false)
  const name = d.name.trim()
  const errors = sinkErrors(saver.errors, name)
  const patch = sinkOf(d)
  const set = (change: Partial<typeof d>) => setDraft((x) => ({ ...x, ...change }))
  const setSecret = (field: SecretField, change: Partial<{ env: string; value: string }>) =>
    setDraft((x) => ({
      ...x,
      secrets: { ...x.secrets, [field]: { env: '', value: '', ...x.secrets[field], ...change } },
    }))
  const setType = (type: OwnSinkKind) =>
    set({
      type,
      ...(sink || !taken.concat(freeName(d.type, taken)).includes(name)
        ? {}
        : { name: freeName(type, taken) }),
    })
  const send = async (value: ReturnType<typeof sinkOf> | null) => {
    if (!(await saver.save({ sinks: { [name]: value } }))) return
    refreshAlerting(dispatch)
    onClose()
  }
  return (
    <Dialog open onClose={onClose} title={sink ? `Sink ${sink.id}` : 'New sink'} size="wide">
      <form
        className="af-form"
        onSubmit={(e) => {
          e.preventDefault()
          void send(patch)
        }}
      >
        {saver.problem ? <Banner tone="danger">{saver.problem.detail || saver.problem.title}</Banner> : null}
        {errors['sink'] ? <Banner tone="danger">{errors['sink']}</Banner> : null}
        <div className="af-grid fill-grid">
          <SelectField
            label="Send to"
            value={d.type}
            options={sinkKinds.map((k) => ({ value: k, label: sinkLabel[k] }))}
            error={errors['type']}
            onChange={(v) => setType(sinkKinds.find((k) => k === v) ?? 'slack')}
          />
          <TextField
            mono
            label="Name"
            value={d.name}
            readOnly={sink !== undefined}
            maxLength={40}
            hint="How this sink is called here"
            error={errors['name']}
            onChange={(v) => set({ name: v })}
          />
        </div>
        <fieldset className="af-set">
          <legend>Send a message when</legend>
          <div className="af-checks">
            {sinkEvents.map(({ event, label }) => (
              <label key={event} className="af-check">
                <input
                  type="checkbox"
                  checked={d.on.includes(event)}
                  onChange={(e) =>
                    set({ on: e.target.checked ? [...d.on, event] : d.on.filter((x) => x !== event) })
                  }
                />
                {label}
              </label>
            ))}
          </div>
          <div className="af-grid fill-grid">
            <SelectField
              label="A finding is raised"
              value={d.severity}
              options={[
                { value: '', label: 'do not send' },
                ...severities.map((s) => ({ value: s, label: `${s} or worse` })),
              ]}
              error={errors['on']}
              onChange={(severity) => set({ severity })}
            />
            <TextField
              mono
              label="Flaky rate goes above, %"
              inputMode="decimal"
              value={d.flaky}
              hint="Empty: do not send"
              onChange={(flaky) => set({ flaky })}
            />
          </div>
        </fieldset>
        <Field
          label="About these repositories"
          hint="One for each line, owner/name or owner/*; empty is every one"
          error={errors['repos']}
        >
          <Textarea mono rows={2} value={d.repos} onChange={(e) => set({ repos: e.target.value })} />
        </Field>
        <fieldset className="af-set">
          <legend>
            {edit.paste ? 'Where it sends, kept on this server only' : 'Where it sends, from variables'}
          </legend>
          <div className="af-grid fill-grid">
            {kindSecrets[d.type].map(({ field, label, optional }) => {
              const at = placeOf(sink, field)
              return edit.paste ? (
                <Field
                  key={field}
                  label={label}
                  hint={
                    at
                      ? `${at}; empty keeps it`
                      : optional
                        ? 'May stay empty'
                        : 'Paste it; it is not shown again'
                  }
                  error={errors[field]}
                >
                  <Input
                    mono
                    type="password"
                    autoComplete="off"
                    value={d.secrets[field]?.value ?? ''}
                    onChange={(e) => setSecret(field, { value: e.target.value })}
                  />
                </Field>
              ) : (
                <Field
                  key={field}
                  label={`${label}, name of the variable`}
                  hint={optional ? 'May stay empty' : 'Set it where the server runs'}
                  error={errors[field]}
                >
                  <Input
                    mono
                    list="sink-variables"
                    value={d.secrets[field]?.env ?? ''}
                    placeholder="MITOSHI_SINK_"
                    onChange={(e) => setSecret(field, { env: e.target.value })}
                  />
                </Field>
              )
            })}
          </div>
          <datalist id="sink-variables">
            {(edit.variables ?? []).map((v) => (
              <option key={v} value={v} />
            ))}
          </datalist>
        </fieldset>
        <DialogActions
          aside={
            sink ? (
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
          <Button variant="primary" type="submit" disabled={saver.saving || !name || patch.on.length === 0}>
            {saver.saving ? 'Saving' : 'Save sink'}
          </Button>
        </DialogActions>
      </form>
    </Dialog>
  )
}
