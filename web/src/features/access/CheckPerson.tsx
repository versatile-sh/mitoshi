import { useState } from 'react'
import { toProblem } from '../../lib/problem'
import { Badge, Input } from '../../ui'
import { Choice } from '../settings/Choice'
import { InlineForm } from '../settings/InlineForm'
import { OpenRow } from '../settings/OpenRow'
import { Fact, Setting } from '../settings/Setting'
import { useLocked } from '../settings/Sheet'
import { useResolveQuery } from './api'
import type { ProviderRow, Resolution, ResolveArgs } from './types'
import { actionText, reachText, roleName, roleTone, ruleText, sourceText } from './words'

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

type Box = {
  key: 'login' | 'email' | 'group' | 'team' | 'org' | 'repo'
  label: string
  help?: string
  example: string
}

const boxes: readonly Box[] = [
  { key: 'login', label: 'GitHub login', example: 'octocat' },
  { key: 'email', label: 'Verified email', example: 'ana@acme.com' },
  { key: 'group', label: 'Groups', help: 'With commas between them.', example: 'platform, testers' },
  { key: 'team', label: 'GitHub teams', example: 'acme/platform' },
  { key: 'org', label: 'GitHub organizations', example: 'acme' },
  { key: 'repo', label: 'Repository', help: 'To see what the person may do in it.', example: 'acme/web' },
]

/** True once the form says something a line could recognise. */
export const saysWho = (a: ResolveArgs): boolean =>
  [a.login, a.email, a.group, a.team, a.org].some((v) => v.trim() !== '')

const Roles = ({ found }: { found: Resolution }) =>
  found.grants.length === 0 ? (
    'No line fits, so this person gets no role.'
  ) : (
    <ul className="st-lines">
      {found.grants.map((g) => (
        <li key={`${g.role} ${g.source}`}>
          <Badge tone={roleTone(g.role)}>{roleName(g.role)}</Badge> for {reachText(g.repos)}, from{' '}
          {sourceText(g.source)}
        </li>
      ))}
    </ul>
  )

/** What the server found for a person: the roles with their lines, and what each action would answer in one repository. */
export const Found = ({ found, repo }: { found: Resolution; repo: string }) => (
  <>
    <Fact label="Role" note={found.note}>
      <Roles found={found} />
    </Fact>
    {found.decisions.length > 0 ? (
      <Fact label={<span className="mono">{repo}</span>} help="What the policy answers there.">
        <ul className="st-lines">
          {found.decisions.map((d) => (
            <li key={d.action} className="ac-answer">
              <Badge tone={d.allow ? 'neutral' : 'danger'}>{d.allow ? 'Allowed' : 'Refused'}</Badge>
              <span>{actionText(d.action)}</span>
              <span className="muted">{ruleText(d.rule)}</span>
            </li>
          ))}
        </ul>
      </Fact>
    ) : null}
  </>
)

/** Asks which roles a person would get, without signing anyone in; the answer stands under the form. */
export const CheckPerson = ({ providers }: { providers: ProviderRow[] }) => {
  const [open, setOpen] = useState(false)
  const [form, setForm] = useState<ResolveArgs>(blank(providers[0]?.id ?? ''))
  const [asked, setAsked] = useState<ResolveArgs | null>(null)
  const { currentData, error } = useResolveQuery(asked ?? blank(''), { skip: asked === null })
  const waiting = asked !== null && currentData === undefined && !error
  const locked = useLocked()
  const set = (patch: Partial<ResolveArgs>) => setForm({ ...form, ...patch })
  return (
    <OpenRow
      id="check"
      label="Check a person"
      help="See the role somebody would get, and why. Nobody is signed in by it."
      open={open}
      onToggle={() => setOpen((was) => !was)}
    >
      <InlineForm
        label="Check a person"
        submitLabel="Check"
        busyLabel="Checking"
        busy={waiting}
        missing={locked || (saysWho(form) ? '' : 'Fill in at least one of them.')}
        problem={error ? toProblem(error).detail || toProblem(error).title : ''}
        onSubmit={() => setAsked({ ...form })}
        onCancel={() => setOpen(false)}
      >
        {providers.length > 1 ? (
          <Setting id="check-provider" label="Signs in with">
            <Choice
              label="Signs in with"
              value={form.provider}
              options={providers.map((p) => ({ value: p.id, text: p.name }))}
              onSelect={(provider) => set({ provider })}
            />
          </Setting>
        ) : null}
        {boxes.map((b) => (
          <Setting
            key={b.key}
            id={`check-${b.key}`}
            label={b.label}
            {...(b.help ? { help: b.help } : {})}
            htmlFor={`check-${b.key}-box`}
          >
            <Input
              id={`check-${b.key}-box`}
              value={form[b.key]}
              placeholder={b.example}
              autoComplete="off"
              onChange={(e) => set({ [b.key]: e.target.value })}
            />
          </Setting>
        ))}
      </InlineForm>
      {asked && currentData ? (
        <div role="status">
          <Found found={currentData} repo={asked.repo.trim()} />
        </div>
      ) : null}
    </OpenRow>
  )
}
