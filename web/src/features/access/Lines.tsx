import { useState } from 'react'
import { href } from '../../app/route'
import { plural } from '../../lib/format'
import { Badge, Button, Input, RouteLink, Switch } from '../../ui'
import { Choice } from '../settings/Choice'
import { OpenRow } from '../settings/OpenRow'
import { Fact, Setting } from '../settings/Setting'
import { settingRow, showSetting } from '../settings/settingAnchor'
import { Group, useLocked } from '../settings/Sheet'
import { isEdited, isUnfinished, lineProblem, withLine, type Line, type LinesDraft } from './lines'
import { mayOpen } from './opening'
import { Reach } from './Reach'
import { bindingKinds } from './read'
import type { Access, BindingKind, BindingRow } from './types'
import { kindText, roleMay, roleName, roleTone, whoText } from './words'

const TITLE = 'Who may read what'

const isKind = (v: string): v is BindingKind => bindingKinds.some((k) => k === v)

const reposOf = (text: string): string[] =>
  text
    .split(',')
    .map((r) => r.trim())
    .filter(Boolean)

const sameList = (a: readonly string[], b: readonly string[]): boolean => a.join('\n') === b.join('\n')

const Gives = ({ row }: { row: BindingRow }) => (
  <>
    <Badge tone={roleTone(row.role)}>{roleName(row.role)}</Badge>
    <span>
      for <Reach repos={row.repos} />
    </span>
    {row.withoutGitHub ? <span>without a GitHub account</span> : null}
  </>
)

type LineProps = {
  line: Line
  access: Access
  open: boolean
  onToggle: () => void
  onChange: (now: BindingRow | null) => void
}

const State = ({ line, problem, onUndo }: { line: Line; problem: string; onUndo: () => void }) => {
  const undo = (
    <Button variant="ghost" className="st-back" onClick={onUndo}>
      Undo
    </Button>
  )
  if (!line.now)
    return (
      <>
        <span className="st-pending">Removed, not saved</span>
        {undo}
      </>
    )
  if (isUnfinished(line)) return <span className="st-pending">New, not filled in</span>
  if (problem) return <span className="field-error">{problem}</span>
  if (line.saved && isEdited(line))
    return (
      <>
        <span className="st-pending">Not saved</span>
        {undo}
      </>
    )
  return line.saved ? <Gives row={line.now} /> : <span className="st-pending">New, not saved</span>
}

const Fields = ({
  line,
  now,
  access,
  onChange,
}: Omit<LineProps, 'open' | 'onToggle'> & { now: BindingRow }) => {
  const [typed, setTyped] = useState('')
  const repos = sameList(reposOf(typed), now.repos) ? typed : now.repos.join(', ')
  const row = `line-${line.at || line.key}`
  const kind = kindText[now.kind]
  const problem = lineProblem(now, access)
  const set = (patch: Partial<BindingRow>) => onChange({ ...now, ...patch })
  const openable = mayOpen(now.kind, access.providers.find((p) => p.id === now.provider)?.kind ?? '')
  const said = (at: string) => {
    if (problem?.at !== at) return null
    if (isUnfinished(line)) return <span>{problem.text}</span>
    return (
      <span className="field-error" data-wrong>
        {problem.text}
      </span>
    )
  }
  return (
    <>
      {access.providers.length > 1 || problem?.at === 'provider' ? (
        <Setting id={`${row}-provider`} label="Signs in with" aside={said('provider')}>
          <Choice
            label="Signs in with"
            value={now.provider}
            placeholder="Choose one"
            options={access.providers.map((p) => ({ value: p.id, text: p.name }))}
            onSelect={(provider) => set({ provider, withoutGitHub: false })}
          />
        </Setting>
      ) : null}
      <Setting id={`${row}-kind`} label="Everyone in" aside={kind.help}>
        <Choice
          label="Everyone in"
          value={now.kind}
          options={bindingKinds.map((k) => ({ value: k, text: kindText[k].name, hint: kindText[k].help }))}
          onSelect={(v) => {
            if (isKind(v)) set({ kind: v, withoutGitHub: false })
          }}
        />
      </Setting>
      <Setting id={`${row}-value`} label={kind.box} htmlFor={`${row}-value-box`} aside={said('value')}>
        <Input
          mono
          id={`${row}-value-box`}
          value={now.value}
          placeholder={kind.example}
          aria-invalid={problem?.at === 'value' && now.value !== '' ? true : undefined}
          onChange={(e) => set({ value: e.target.value })}
        />
      </Setting>
      <Setting id={`${row}-role`} label="Gets the role" aside={roleMay(now.role)}>
        <Choice
          label="Gets the role"
          value={now.role}
          options={access.roleNames.map((r) => ({ value: r, text: roleName(r), hint: roleMay(r) }))}
          onSelect={(role) => set({ role })}
        />
      </Setting>
      <Setting
        id={`${row}-repos`}
        label="Repositories"
        help={
          now.withoutGitHub
            ? 'The full name of each one, with commas between them.'
            : 'Leave it empty for every one the person reads at GitHub. A star stands for any text.'
        }
        htmlFor={`${row}-repos-box`}
        aside={said('opening')}
      >
        <Input
          mono
          id={`${row}-repos-box`}
          value={repos}
          placeholder={now.withoutGitHub ? 'acme/site, acme/api' : 'acme/*, web-*'}
          onChange={(e) => {
            setTyped(e.target.value)
            set({ repos: reposOf(e.target.value) })
          }}
        />
      </Setting>
      {openable ? (
        <Setting
          toggle
          id={`${row}-open`}
          label="Without a GitHub account"
          help="They read runs, timings, tests and the diagnosis of the named repositories through the GitHub App. They get no source text, raw log, export or action, and every read is in the audit log."
        >
          <Switch
            hideLabel
            label="Without a GitHub account"
            checked={now.withoutGitHub}
            onChange={(withoutGitHub) => set({ withoutGitHub })}
          />
        </Setting>
      ) : null}
      <Setting
        id={`${row}-remove`}
        label="Remove this line"
        help="Who matches no other line is signed out within minutes."
      >
        <Button onClick={() => onChange(null)}>Remove</Button>
      </Setting>
    </>
  )
}

const providerName = (access: Access, id: string): string =>
  access.providers.find((p) => p.id === id)?.name ?? id

const ReadLine = ({ row, access }: { row: BindingRow; access: Access }) => (
  <Fact label={whoText(row)} help={`Signs in with ${providerName(access, row.provider)}`}>
    <span className="st-gives">
      <Gives row={row} />
    </span>
  </Fact>
)

const LineRow = ({ line, access, open, onToggle, onChange }: LineProps) => {
  const now = line.now
  const shown = now ?? line.saved
  if (!shown) return null
  const problem = open ? '' : (lineProblem(now, access)?.text ?? '')
  return (
    <OpenRow
      id={`line-${line.at || line.key}`}
      label={shown.value.trim() === '' ? 'New line' : whoText(shown)}
      {...(line.at > 0 ? { code: `line ${line.at}` } : {})}
      help={`Signs in with ${providerName(access, shown.provider)}`}
      open={open && now !== null}
      onToggle={onToggle}
      aside={<State line={line} problem={problem} onUndo={() => onChange(line.saved)} />}
    >
      {now ? <Fields line={line} now={now} access={access} onChange={onChange} /> : null}
    </OpenRow>
  )
}

const blank = (access: Access): BindingRow => ({
  provider: access.providers[0]?.id ?? '',
  kind: access.providers[0]?.kind === 'github' ? 'github_team' : 'group',
  value: '',
  role: access.roleNames.includes('viewer') ? 'viewer' : (access.roleNames[0] ?? ''),
  repos: [],
  withoutGitHub: false,
})

const showNewLine = (): void => {
  const row = settingRow('line-new-0-value')
  if (row) showSetting(row)
}

export type LinesProps = {
  access: Access
  lines: readonly Line[]
  draft: LinesDraft
  onChange: (draft: LinesDraft) => void
}

/** Who gets which role when they sign in: each line changes under itself and waits for Save. */
export const Lines = ({ access, lines, draft, onChange }: LinesProps) => {
  const [open, setOpen] = useState<string | null>(null)
  const locked = useLocked() !== ''
  const policy = (
    <RouteLink className="goes" to={href({ name: 'settings', tab: 'policy' })}>
      Open the policy
    </RouteLink>
  )
  if (!access.editable && access.bindings.length === 0)
    return (
      <Group title={TITLE}>
        <Fact id="bindings" label="Roles by group, team or email" help="Lines that give a role at sign-in.">
          This server uses none. The policy file alone decides. {policy}
        </Fact>
      </Group>
    )
  if (!access.editable)
    return (
      <Group
        id="bindings"
        title={TITLE}
        note={
          <>
            {plural(access.bindings.length, 'line')}, which cannot be changed on this page. {policy}
          </>
        }
      >
        {lines.map(({ key, saved }) => (saved ? <ReadLine key={key} row={saved} access={access} /> : null))}
      </Group>
    )
  return (
    <Group
      id="bindings"
      title={TITLE}
      note={
        <>
          {plural(access.bindings.length, 'line')}, looked at when a person signs in and every few minutes.
          GitHub and the policy still have to agree. {policy}
        </>
      }
    >
      <Setting
        id="new-line"
        label="Give a role to more people"
        help="A line names a team, an organization, a group or an email domain and the role it gets."
      >
        <Button
          icon="plus"
          onClick={() => {
            onChange({ ...draft, added: [blank(access), ...draft.added] })
            setOpen('new-0')
            requestAnimationFrame(showNewLine)
          }}
        >
          New line
        </Button>
      </Setting>
      {lines.length === 0 ? (
        <p className="st-row muted">Nobody gets a role yet, so only the policy lets people in.</p>
      ) : (
        lines.map((line) => (
          <LineRow
            key={line.key}
            line={line}
            access={access}
            open={open === line.key}
            onToggle={() => setOpen((was) => (was === line.key ? null : line.key))}
            onChange={(now) => {
              if (!locked) onChange(withLine(draft, line, now))
              if (now === null) setOpen(null)
            }}
          />
        ))
      )}
    </Group>
  )
}
