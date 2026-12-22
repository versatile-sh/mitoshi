import { useState } from 'react'
import { Input } from '../../ui'
import { InlineForm } from '../settings/InlineForm'
import { NumberBox, Setting } from '../settings/Setting'
import { Ticks } from '../settings/Ticks'
import { emptyTokenForm, formProblem, scopeHint, scopeLabel, toggleScope } from './model'
import type { TokenForm, TokenLimits } from './types'

export type NewTokenProps = {
  limits: TokenLimits
  /** The service account the token is for; without it the token is the person's own. */
  account?: string
  busy: boolean
  problem: string
  onCreate: (form: TokenForm) => void
  onCancel: () => void
}

/** The form of a new token, in the rows of the section: its name, what it may do, which repositories it reads and for how long. */
export const NewToken = ({ limits, account, busy, problem, onCreate, onCancel }: NewTokenProps) => {
  const [form, setForm] = useState<TokenForm>(() => emptyTokenForm(limits))
  const set = (patch: Partial<TokenForm>) => setForm((f) => ({ ...f, ...patch }))
  const row = account ? `token-${account}` : 'token'
  return (
    <InlineForm
      label={account ? `New token for ${account}` : 'New token'}
      submitLabel="Create token"
      busyLabel="Creating"
      busy={busy}
      missing={formProblem(form, limits)}
      problem={problem}
      onSubmit={() => onCreate(form)}
      onCancel={onCancel}
    >
      <Setting
        id={`${row}-name`}
        label="Name"
        help="What uses it, to know it again later."
        htmlFor={`${row}-name-box`}
      >
        <Input
          id={`${row}-name-box`}
          value={form.name}
          placeholder="deploy script"
          maxLength={100}
          onChange={(e) => set({ name: e.target.value })}
        />
      </Setting>
      <Setting
        id={`${row}-scopes`}
        label="What it may do"
        help={
          account
            ? 'Never more than the role of the account allows.'
            : 'Never more than you may do yourself. It stops when you lose access.'
        }
      >
        <Ticks
          label="What it may do"
          options={limits.scopes.map((s) => ({ value: s, label: scopeLabel[s], hint: scopeHint[s] }))}
          values={form.scopes}
          onToggle={(scope, on) => set({ scopes: toggleScope(form.scopes, scope, on) })}
        />
      </Setting>
      <Setting
        id={`${row}-repos`}
        label="Repositories"
        help={
          account
            ? 'Leave it empty for all the account may read.'
            : 'Leave it empty for every one you may read.'
        }
        htmlFor={`${row}-repos-box`}
      >
        <Input
          mono
          id={`${row}-repos-box`}
          value={form.repos}
          placeholder="acme/*, acme/web"
          onChange={(e) => set({ repos: e.target.value })}
        />
      </Setting>
      <Setting
        id={`${row}-days`}
        label="Works for"
        htmlFor={`${row}-days-box`}
        aside={`Usual ${limits.defaultDays}, at most ${limits.maxDays}`}
      >
        <NumberBox
          id={`${row}-days-box`}
          value={String(form.days || '')}
          unit="days"
          invalid={form.days < 1 || form.days > limits.maxDays}
          disabled={busy}
          onChange={(text) => set({ days: Number.parseInt(text, 10) || 0 })}
        />
      </Setting>
    </InlineForm>
  )
}
