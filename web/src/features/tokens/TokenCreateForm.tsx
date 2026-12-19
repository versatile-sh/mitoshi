import { useState } from 'react'
import { Button, Switch, TextField } from '../../ui'
import { emptyTokenForm, formProblem, scopeHint, scopeLabel, toggleScope } from './model'
import type { TokenForm, TokenLimits, TokenScope } from './types'

export type TokenCreateFormProps = {
  limits: TokenLimits
  busy: boolean
  onCreate: (form: TokenForm) => Promise<boolean>
  submitLabel?: string
}

/** Name, scopes, optional repository limits and expiry of a new token; the form clears once the server accepts it. */
export const TokenCreateForm = ({
  limits,
  busy,
  onCreate,
  submitLabel = 'Create token',
}: TokenCreateFormProps) => {
  const [form, setForm] = useState<TokenForm>(() => emptyTokenForm(limits))
  const problem = formProblem(form, limits)
  const set = (patch: Partial<TokenForm>) => setForm((f) => ({ ...f, ...patch }))
  const submit = () => {
    if (problem === '' && !busy) void onCreate(form).then((ok) => ok && setForm(emptyTokenForm(limits)))
  }
  return (
    <form
      className="tk-form fill-grid"
      onSubmit={(e) => {
        e.preventDefault()
        submit()
      }}
    >
      <TextField
        label="Name"
        value={form.name}
        onChange={(name) => set({ name })}
        placeholder="deploy script"
        maxLength={100}
      />
      <TextField
        label="Expires in (days)"
        type="number"
        value={String(form.days)}
        onChange={(v) => set({ days: Number.parseInt(v, 10) || 0 })}
        hint={`Default ${limits.defaultDays}, at most ${limits.maxDays}.`}
        min={1}
        max={limits.maxDays}
      />
      <TextField
        label="Repositories (optional)"
        value={form.repos}
        onChange={(repos) => set({ repos })}
        placeholder="acme/*, acme/web"
        hint="Empty means every repository you may read."
      />
      <fieldset className="tk-scopes">
        <legend>Scopes</legend>
        {limits.scopes.map((s: TokenScope) => (
          <div key={s} className="tk-scope">
            <Switch
              label={scopeLabel[s]}
              checked={form.scopes.includes(s)}
              onChange={(on) => set({ scopes: toggleScope(form.scopes, s, on) })}
            />
            <span className="muted tk-hint">{scopeHint[s]}</span>
          </div>
        ))}
      </fieldset>
      <div className="tk-submit">
        <Button type="submit" variant="primary" icon="plus" disabled={problem !== '' || busy}>
          {busy ? 'Creating' : submitLabel}
        </Button>
        {form.name !== '' && problem !== '' ? <span className="muted tk-hint">{problem}</span> : null}
      </div>
    </form>
  )
}
