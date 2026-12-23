import { useState } from 'react'
import { plural } from '../../lib/format'
import { toProblem } from '../../lib/problem'
import { Badge, Button, ErrorState, Input, Skeleton } from '../../ui'
import { reachText, roleMay, roleName, roleTone } from '../access/words'
import { Choice } from '../settings/Choice'
import { InlineForm } from '../settings/InlineForm'
import { OpenRow } from '../settings/OpenRow'
import { Setting } from '../settings/Setting'
import { Group } from '../settings/Sheet'
import {
  useCreateAccountTokenMutation,
  useDeleteServiceAccountMutation,
  usePutServiceAccountMutation,
  useServiceAccountsQuery,
} from './api'
import { accountProblem, toAccountWire, toTokenWire } from './model'
import { NewToken } from './NewToken'
import { SecretNotice } from './SecretNotice'
import type { AccountForm, AccountList, ServiceAccount, TokenForm, TokenLimits } from './types'
import { unavailable } from './unavailable'
import './tokens.css'

const LIMITS: TokenLimits = {
  defaultDays: 90,
  maxDays: 365,
  maxTokens: 50,
  scopes: ['read', 'ingest', 'metrics', 'admin'],
}

const problemOf = (error: unknown, fallback: string): string =>
  error ? toProblem(error).detail || fallback : ''

const formOf = (a: ServiceAccount): AccountForm => ({
  name: a.name,
  description: a.description,
  role: a.role,
  repos: a.repos.join(', '),
})

type AccountFieldsProps = {
  roles: readonly string[]
  taken: readonly string[]
  /** The account that is being changed; without it the form makes a new one. */
  account?: ServiceAccount
  onDone: () => void
}

const AccountFields = ({ roles, taken, account, onDone }: AccountFieldsProps) => {
  const [form, setForm] = useState<AccountForm>(
    account ? formOf(account) : { name: '', description: '', role: roles[0] ?? 'viewer', repos: '' },
  )
  const [put, putting] = usePutServiceAccountMutation()
  const set = (patch: Partial<AccountForm>) => setForm((f) => ({ ...f, ...patch }))
  const name = form.name.trim().toLowerCase()
  const row = account ? `account-${account.name}` : 'new-account'
  const missing =
    !account && taken.includes(name) ? 'There is an account with that name.' : accountProblem(form)
  return (
    <InlineForm
      label={account ? `Change ${account.name}` : 'New service account'}
      submitLabel={account ? 'Save the account' : 'Create the account'}
      busyLabel="Saving"
      busy={putting.isLoading}
      missing={missing}
      problem={problemOf(putting.error, 'The account was not saved.')}
      onSubmit={() =>
        void put({ name, body: toAccountWire(form) }).then((res) => {
          if (!('error' in res)) onDone()
        })
      }
      onCancel={onDone}
    >
      {account ? null : (
        <Setting
          id={`${row}-name`}
          label="Name"
          help="Small letters, digits, - and _. It cannot be changed later."
          htmlFor={`${row}-name-box`}
        >
          <Input
            mono
            id={`${row}-name-box`}
            value={form.name}
            placeholder="ci-bot"
            maxLength={63}
            onChange={(e) => set({ name: e.target.value })}
          />
        </Setting>
      )}
      <Setting id={`${row}-about`} label="What it is for" htmlFor={`${row}-about-box`}>
        <Input
          id={`${row}-about-box`}
          value={form.description}
          placeholder="Posts the weekly report"
          maxLength={300}
          onChange={(e) => set({ description: e.target.value })}
        />
      </Setting>
      <Setting id={`${row}-role`} label="Role" aside={roleMay(form.role)}>
        <Choice
          label="Role"
          value={form.role}
          options={roles.map((r) => ({ value: r, text: roleName(r), hint: roleMay(r) }))}
          onSelect={(role) => set({ role })}
        />
      </Setting>
      <Setting
        id={`${row}-repos`}
        label="Repositories"
        help="Leave it empty for all of them."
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
    </InlineForm>
  )
}

type Doing = 'token' | 'change' | 'remove' | null

const Account = ({ account, roles }: { account: ServiceAccount; roles: readonly string[] }) => {
  const [open, setOpen] = useState(false)
  const [doing, setDoing] = useState<Doing>(null)
  const [secret, setSecret] = useState<{ name: string; value: string } | null>(null)
  const [mint, minting] = useCreateAccountTokenMutation()
  const [remove, removing] = useDeleteServiceAccountMutation()
  const row = `account-${account.name}`
  const flip = (what: Doing) => () => {
    minting.reset()
    setSecret(null)
    setDoing((was) => (was === what ? null : what))
  }
  const create = async (form: TokenForm) => {
    const { data } = await mint({ account: account.name, body: toTokenWire(form) })
    if (!data) return
    setSecret({ name: data.token.name, value: data.secret })
    setDoing(null)
  }
  return (
    <OpenRow
      id={row}
      label={<span className="mono">{account.name}</span>}
      help={account.description}
      open={open}
      onToggle={() => setOpen((was) => !was)}
      aside={
        <>
          <Badge tone={roleTone(account.role)}>{roleName(account.role)}</Badge>
          <span>{reachText(account.repos)}</span>
        </>
      }
    >
      <Setting id={`${row}-token`} label="New token" help="It is shown once, when you create it.">
        <Button icon="plus" aria-expanded={doing === 'token'} onClick={flip('token')}>
          New token
        </Button>
      </Setting>
      {doing === 'token' ? (
        <NewToken
          limits={LIMITS}
          account={account.name}
          busy={minting.isLoading}
          problem={problemOf(minting.error, 'The token was not created.')}
          onCreate={(form) => void create(form)}
          onCancel={() => setDoing(null)}
        />
      ) : null}
      {secret ? (
        <SecretNotice name={secret.name} secret={secret.value} onDone={() => setSecret(null)} />
      ) : null}
      <Setting id={`${row}-change`} label="Role and repositories" help={roleMay(account.role)}>
        <Button aria-expanded={doing === 'change'} onClick={flip('change')}>
          Change
        </Button>
      </Setting>
      {doing === 'change' ? (
        <AccountFields roles={roles} taken={[]} account={account} onDone={() => setDoing(null)} />
      ) : null}
      <Setting
        id={`${row}-remove`}
        label="Delete the account"
        help="Its tokens stop at once."
        aside={
          removing.error ? (
            <span className="field-error" role="alert">
              {problemOf(removing.error, 'The account was not deleted.')}
            </span>
          ) : null
        }
      >
        {doing === 'remove' ? (
          <>
            <Button disabled={removing.isLoading} onClick={() => void remove(account.name)}>
              {removing.isLoading ? 'Deleting' : 'Delete it now'}
            </Button>
            <Button variant="ghost" disabled={removing.isLoading} onClick={() => setDoing(null)}>
              Keep
            </Button>
          </>
        ) : (
          <Button onClick={flip('remove')}>Delete</Button>
        )}
      </Setting>
    </OpenRow>
  )
}

const Accounts = ({ accounts, roles }: AccountList) => {
  const [adding, setAdding] = useState(false)
  return (
    <>
      <Setting
        id="new-account"
        label="New service account"
        help="A name for a script or a robot, with a role and tokens of its own. It works on when a person leaves."
      >
        <Button icon="plus" aria-expanded={adding} onClick={() => setAdding((was) => !was)}>
          New account
        </Button>
      </Setting>
      {adding ? (
        <AccountFields roles={roles} taken={accounts.map((a) => a.name)} onDone={() => setAdding(false)} />
      ) : null}
      {accounts.length === 0 ? (
        <p className="st-row muted">There is none.</p>
      ) : (
        accounts.map((a) => <Account key={a.name} account={a} roles={roles} />)
      )}
    </>
  )
}

/** The accounts of machines: each has a role, may be limited to repositories, and its tokens never do more. */
export const ServiceAccounts = () => {
  const { data, isLoading, isError, error, refetch } = useServiceAccountsQuery()
  if (isError && unavailable(error)) return null
  return (
    <Group
      id="service-accounts"
      title="Service accounts"
      {...(data && data.accounts.length > 0 ? { note: plural(data.accounts.length, 'account') } : {})}
    >
      {data ? (
        <Accounts {...data} />
      ) : (
        <div className="st-blank">
          {isLoading ? <Skeleton lines={3} /> : <ErrorState error={error} onRetry={() => void refetch()} />}
        </div>
      )}
    </Group>
  )
}
