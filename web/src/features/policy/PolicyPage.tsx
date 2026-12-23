import { useState } from 'react'
import { href } from '../../app/route'
import { plural } from '../../lib/format'
import { isNotFound } from '../../lib/problem'
import { sessionOf } from '../../shell/session'
import { useConfig } from '../../app/config'
import { Badge, Button, RouteLink, SearchField } from '../../ui'
import { actionsText, actionText, roleMay, roleName, roleTone } from '../access/words'
import { openHelp } from '../help/helpStore'
import { useLock } from '../settings/lock'
import { Notice } from '../settings/Notice'
import { Fact } from '../settings/Setting'
import { Group, Sheet } from '../settings/Sheet'
import { usePolicyViewQuery } from './api'
import { rulesNamed, type PolicyRuleView, type PolicyView } from './governance'
import { TryPolicy } from './TryPolicy'
import './policy.css'

const SEARCH_FROM = 8

const ReadHow = ({ children }: { children: string }) => (
  <Button
    variant="ghost"
    className="st-back"
    onClick={() => openHelp({ view: 'guide', guide: '07-auth-and-access' })}
  >
    {children}
  </Button>
)

const Conditions = ({ label, all, none }: { label: string; all: readonly string[]; none: string }) => (
  <div>
    <dt>{label}</dt>
    {all.length === 0 ? <dd>{none}</dd> : all.map((text) => <dd key={text}>{text}</dd>)}
  </div>
)

const RuleRow = ({ rule, at }: { rule: PolicyRuleView; at: number }) => {
  const denies = rule.effect === 'deny'
  return (
    <li>
      <div className="st-row po-rule">
        <div className="st-text">
          <span className="st-name po-name">
            <span className="mono">{rule.id}</span>
            <Badge tone={denies ? 'danger' : 'neutral'}>{denies ? 'Refuses' : 'Allows'}</Badge>
          </span>
          <span className="st-help">Rule {at} of the file</span>
        </div>
        <dl className="po-parts">
          <Conditions label="Who" all={rule.who} none="Everyone who is signed in" />
          <Conditions label="Where" all={rule.where} none="Every repository" />
          <Conditions
            label="What"
            all={rule.actions.map(actionText)}
            none={!denies && rule.byRole ? 'What the role may do' : 'Everything'}
          />
        </dl>
      </div>
    </li>
  )
}

const Rules = ({ rules }: { rules: readonly PolicyRuleView[] }) => {
  const [query, setQuery] = useState('')
  const shown = rulesNamed(rules, query)
  const count = plural(rules.length, 'rule')
  return (
    <Group
      id="rules"
      title="Rules"
      note={
        query.trim()
          ? `${shown.length} of ${count}`
          : 'A rule that refuses wins over all that allow. What no rule allows is refused.'
      }
      {...(rules.length >= SEARCH_FROM
        ? {
            tools: (
              <SearchField
                label="Search the rules"
                placeholder="Search by name, role or owner"
                value={query}
                onChange={setQuery}
              />
            ),
          }
        : {})}
    >
      {rules.length === 0 ? (
        <p className="st-row muted">
          <span>
            There is none, so everything is refused. <ReadHow>Read how to write one</ReadHow>
          </span>
        </p>
      ) : shown.length === 0 ? (
        <p className="st-row muted">No rule fits that.</p>
      ) : (
        <ul className="st-list" aria-label="Rules">
          {shown.map(({ rule, at }) => (
            <RuleRow key={rule.id} rule={rule} at={at} />
          ))}
        </ul>
      )}
    </Group>
  )
}

const Roles = ({ policy, admin }: { policy: PolicyView; admin: boolean }) => (
  <Group
    id="roles"
    title="Roles"
    note={
      <>
        A group of the sign-in provider gives a role, and so does a line of Access.{' '}
        {admin ? (
          <RouteLink className="goes" to={href({ name: 'settings', tab: 'access' })}>
            Open Access
          </RouteLink>
        ) : null}
      </>
    }
  >
    {policy.roles.map((r) => (
      <Fact
        key={r.name}
        label={<Badge tone={roleTone(r.name)}>{roleName(r.name)}</Badge>}
        help={roleMay(r.name)}
        note={actionsText(r.grants)}
      >
        {r.groups.length > 0
          ? `Given to ${r.groups.length === 1 ? 'the group' : 'the groups'} ${r.groups.join(', ')}.`
          : 'No group gives it.'}
      </Fact>
    ))}
  </Group>
)

/** The section once its answer is here. */
export const PolicyBody = ({ policy }: { policy: PolicyView }) => {
  const { isAdmin } = sessionOf(useConfig())
  return (
    <Sheet tab="policy" locked={useLock()}>
      <Group title="Try it">
        <TryPolicy />
      </Group>
      <Rules rules={policy.rules} />
      <Roles policy={policy} admin={isAdmin} />
    </Sheet>
  )
}

/** The policy as the server read it from its file: its rules in their order, its roles, and a way to ask it. Nothing is changed here. */
export const PolicyPage = () => {
  const { data, isLoading, isError, error, refetch } = usePolicyViewQuery()
  if (isLoading) return <Notice tab="policy" loading />
  if (isError && isNotFound(error))
    return (
      <Notice
        tab="policy"
        title="Only an administrator or an auditor can open this"
        why="Ask an administrator of this server for one of the two roles."
      />
    )
  if (isError || !data) return <Notice tab="policy" error={error} onRetry={() => void refetch()} />
  return <PolicyBody policy={data} />
}
