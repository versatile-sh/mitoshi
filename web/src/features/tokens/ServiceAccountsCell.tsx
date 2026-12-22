import { useState } from 'react'
import { toProblem } from '../../lib/problem'
import {
  Badge,
  Banner,
  Button,
  Cell,
  ChipList,
  ErrorState,
  SelectField,
  Skeleton,
  Table,
  TextField,
} from '../../ui'
import { GuidedEmpty, docsAction } from '../onboarding/empty'
import {
  useCreateAccountTokenMutation,
  useDeleteServiceAccountMutation,
  usePutServiceAccountMutation,
  useServiceAccountsQuery,
} from './api'
import { accountProblem, toAccountWire, toTokenWire } from './model'
import { SecretNotice } from './SecretNotice'
import { TokenCreateForm } from './TokenCreateForm'
import { unavailable } from './unavailable'
import type { AccountForm, ServiceAccount, TokenForm, TokenLimits } from './types'
import './tokens.css'

const fallbackLimits: TokenLimits = {
  defaultDays: 90,
  maxDays: 365,
  maxTokens: 50,
  scopes: ['read', 'ingest', 'metrics', 'admin'],
}

const emptyAccount = (role: string): AccountForm => ({ name: '', description: '', role, repos: '' })

const AccountEditor = ({
  roles,
  busy,
  onSave,
}: {
  roles: string[]
  busy: boolean
  onSave: (f: AccountForm) => Promise<boolean>
}) => {
  const [form, setForm] = useState<AccountForm>(() => emptyAccount(roles[0] ?? 'viewer'))
  const problem = accountProblem(form)
  const set = (patch: Partial<AccountForm>) => setForm((f) => ({ ...f, ...patch }))
  return (
    <form
      className="tk-form fill-grid"
      onSubmit={(e) => {
        e.preventDefault()
        if (problem === '' && !busy) void onSave(form).then((ok) => ok && setForm(emptyAccount(form.role)))
      }}
    >
      <TextField
        label="Name"
        value={form.name}
        onChange={(name) => set({ name })}
        placeholder="ci-bot"
        maxLength={63}
      />
      <SelectField
        label="Role"
        value={form.role}
        options={roles.map((r) => ({ value: r, label: r }))}
        onChange={(role) => set({ role })}
      />
      <TextField
        label="Repositories (optional)"
        value={form.repos}
        onChange={(repos) => set({ repos })}
        placeholder="acme/*"
      />
      <TextField
        label="Description"
        value={form.description}
        onChange={(description) => set({ description })}
        maxLength={300}
      />
      <div className="tk-submit">
        <Button type="submit" variant="primary" icon="plus" disabled={problem !== '' || busy}>
          Save account
        </Button>
        {form.name !== '' && problem !== '' ? <span className="muted tk-hint">{problem}</span> : null}
      </div>
    </form>
  )
}

type RowProps = {
  account: ServiceAccount
  minting: boolean
  busy: boolean
  onMint: () => void
  onDelete: () => void
}

const Row = ({ account, minting, busy, onMint, onDelete }: RowProps) => {
  const [asking, setAsking] = useState(false)
  return (
    <tr className="tk-top">
      <td>
        <span className="mono">{account.name}</span>
        {account.description ? <span className="muted tk-hint"> {account.description}</span> : null}
      </td>
      <td>
        <Badge tone={account.role === 'admin' ? 'accent' : 'neutral'}>{account.role}</Badge>
      </td>
      <td>
        {account.repos.length > 0 ? <ChipList values={account.repos} /> : <span className="muted">All</span>}
      </td>
      <td className="tk-nowrap">
        <Button variant="secondary" icon="key" disabled={busy} aria-pressed={minting} onClick={onMint}>
          New token
        </Button>
        {asking ? (
          <>
            <Button variant="primary" disabled={busy} onClick={onDelete}>
              Delete and revoke
            </Button>
            <Button variant="ghost" onClick={() => setAsking(false)}>
              Keep
            </Button>
          </>
        ) : (
          <Button
            variant="ghost"
            icon="x-circle"
            aria-label={`Delete ${account.name}`}
            disabled={busy}
            onClick={() => setAsking(true)}
          />
        )}
      </td>
    </tr>
  )
}

/** Non-human identities: each has a role and optional repository limits, and its tokens never act beyond them. Deleting one revokes its tokens. */
export const ServiceAccountsCell = () => {
  const { data, isLoading, isError, error, refetch } = useServiceAccountsQuery()
  const [save, saving] = usePutServiceAccountMutation()
  const [remove, removing] = useDeleteServiceAccountMutation()
  const [mint, minting] = useCreateAccountTokenMutation()
  const [target, setTarget] = useState<string | null>(null)
  const [secret, setSecret] = useState<{ name: string; value: string } | null>(null)
  const [failure, setFailure] = useState('')
  if (isError && unavailable(error)) return null
  const fail = (e: unknown, fallback: string) => setFailure(toProblem(e).detail || fallback)
  const onSave = async (form: AccountForm): Promise<boolean> => {
    setFailure('')
    const res = await save({ name: form.name.trim().toLowerCase(), body: toAccountWire(form) })
    if ('error' in res) fail(res.error, 'The service account could not be saved.')
    return !('error' in res)
  }
  const onMint = async (form: TokenForm): Promise<boolean> => {
    if (!target) return false
    setFailure('')
    const res = await mint({ account: target, body: toTokenWire(form) })
    if ('error' in res) {
      fail(res.error, 'The token could not be created.')
      return false
    }
    if (res.data) {
      setSecret({ name: `${target} / ${res.data.token.name}`, value: res.data.secret })
      setTarget(null)
    }
    return true
  }
  const accounts = data?.accounts ?? []
  return (
    <Cell
      id="access-service-accounts"
      title="Service accounts"
      info="A service account acts with its role, limited to its repositories, with no GitHub sign-in. Use one for automation that must outlive any person."
      meta={data ? `${accounts.length} accounts` : undefined}
      metaReserve="00 accounts"
      data={accounts}
      span="full"
      size="flow"
      reason="The editor keeps its forms below the rows, so the page scrolls."
    >
      {isLoading ? <Skeleton lines={4} /> : null}
      {isError ? <ErrorState error={error} onRetry={() => void refetch()} /> : null}
      {failure ? <Banner tone="danger">{failure}</Banner> : null}
      {secret ? (
        <SecretNotice name={secret.name} secret={secret.value} onDone={() => setSecret(null)} />
      ) : null}
      {data ? (
        <div className="tk-stack">
          {accounts.length === 0 ? (
            <GuidedEmpty
              title="No service accounts"
              why="Create one to give automation its own role and tokens."
              action={docsAction('AUTH.md', 'Read how service accounts work', '#service-accounts')}
            />
          ) : (
            <Table sticky="wide">
              <thead>
                <tr>
                  <th scope="col">Account</th>
                  <th scope="col">Role</th>
                  <th scope="col">Repositories</th>
                  <th scope="col" />
                </tr>
              </thead>
              <tbody>
                {accounts.map((a) => (
                  <Row
                    key={a.name}
                    account={a}
                    minting={target === a.name}
                    busy={removing.isLoading}
                    onMint={() => setTarget(target === a.name ? null : a.name)}
                    onDelete={() => void remove(a.name)}
                  />
                ))}
              </tbody>
            </Table>
          )}
          {target ? (
            <div className="tk-mint">
              <p className="muted">
                New token for <span className="mono">{target}</span>
              </p>
              <TokenCreateForm
                limits={fallbackLimits}
                busy={minting.isLoading}
                onCreate={onMint}
                submitLabel="Create token"
              />
            </div>
          ) : null}
          <AccountEditor roles={data.roles} busy={saving.isLoading} onSave={onSave} />
        </div>
      ) : null}
    </Cell>
  )
}
