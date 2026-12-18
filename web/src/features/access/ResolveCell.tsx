import { useState } from 'react'
import { Badge, Button, Cell, ErrorState, Note, Skeleton } from '../../ui'
import { useResolveQuery } from './api'
import { Chips } from './Chips'
import { SelectField, TextField } from './fields'
import type { ProviderRow, ResolveArgs } from './types'

const blank = (provider: string): ResolveArgs => ({
  provider,
  login: '',
  email: '',
  emailVerified: true,
  group: '',
  team: '',
  org: '',
  repo: '',
})

const Result = ({ args }: { args: ResolveArgs }) => {
  const { data, isFetching, isError, error } = useResolveQuery(args)
  if (isFetching) return <Skeleton lines={3} />
  if (isError) return <ErrorState error={error} />
  if (!data) return <Note>The server answered with something unreadable.</Note>
  return (
    <div className="ac-result">
      <p>
        {data.access ? 'Gets' : 'Gets no role.'}{' '}
        {data.roles.map((r) => (
          <Badge key={r} tone={r === 'admin' ? 'accent' : 'ok'}>
            {r}
          </Badge>
        ))}
      </p>
      <ul className="ac-conds">
        {data.grants.map((g) => (
          <li key={g.source}>
            <span className="mono">{g.source}</span>
            {g.repos.length > 0 ? (
              <Chips values={g.repos} />
            ) : (
              <span className="muted">all repositories</span>
            )}
          </li>
        ))}
      </ul>
      {data.decisions.length > 0 ? (
        <ul className="ac-conds">
          {data.decisions.map((d) => (
            <li key={d.action}>
              <Badge tone={d.allow ? 'ok' : 'danger'}>{d.allow ? 'allow' : 'deny'}</Badge>
              <span className="mono">{d.action}</span>
              <span className="muted ac-label">{d.rule}</span>
            </li>
          ))}
        </ul>
      ) : null}
      <Note>{data.note}</Note>
    </div>
  )
}

/** Dry run: enter a provider, groups, teams or email and see which roles the bindings give, without signing anyone in. */
export const ResolveCell = ({ providers }: { providers: ProviderRow[] }) => {
  const [form, setForm] = useState<ResolveArgs>(blank(providers[0]?.id ?? ''))
  const [asked, setAsked] = useState<ResolveArgs | null>(null)
  const set = (patch: Partial<ResolveArgs>) => setForm({ ...form, ...patch })
  return (
    <Cell
      id="access-resolve"
      title="Who gets what"
      info="Uses the bindings and the policy only. GitHub still decides per request which repositories a person can read."
      span="full"
    >
      <form
        className="ac-form"
        onSubmit={(e) => {
          e.preventDefault()
          setAsked(form)
        }}
      >
        <SelectField
          label="Provider"
          value={form.provider}
          options={providers.map((p) => ({ value: p.id, label: p.name }))}
          onChange={(provider) => set({ provider })}
        />
        <TextField label="GitHub login" value={form.login} onChange={(login) => set({ login })} />
        <TextField
          label="Verified email"
          value={form.email}
          onChange={(email) => set({ email })}
          placeholder="ana@acme.com"
        />
        <TextField label="Groups (comma separated)" value={form.group} onChange={(group) => set({ group })} />
        <TextField
          label="GitHub teams"
          value={form.team}
          onChange={(team) => set({ team })}
          placeholder="acme/platform"
        />
        <TextField
          label="GitHub organizations"
          value={form.org}
          onChange={(org) => set({ org })}
          placeholder="acme"
        />
        <TextField
          label="Repository to test"
          value={form.repo}
          onChange={(repo) => set({ repo })}
          placeholder="acme/web"
        />
        <Button type="submit" variant="primary" icon="search" disabled={form.provider === ''}>
          Check
        </Button>
      </form>
      {asked ? <Result args={asked} /> : null}
    </Cell>
  )
}
