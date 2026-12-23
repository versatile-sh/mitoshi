import { own } from '../../lib/own'
import type { Tone } from '../../ui'
import type { BindingKind, BindingRow } from './types'

type KindText = { name: string; box: string; example: string; help: string }

/** How a line recognises a person: what it is called, what its box asks for and an example. */
export const kindText: Record<BindingKind, KindText> = {
  group: {
    name: 'Group',
    box: 'Name of the group',
    example: 'platform',
    help: 'As the sign-in provider sends it.',
  },
  github_team: {
    name: 'GitHub team',
    box: 'Team',
    example: 'acme/platform',
    help: 'The organization, a slash and the team.',
  },
  github_org: {
    name: 'GitHub organization',
    box: 'Organization',
    example: 'acme',
    help: 'Every member of it.',
  },
  email_domain: {
    name: 'Email domain',
    box: 'Domain',
    example: 'acme.com',
    help: 'Every verified address that ends in it.',
  },
}

/** Who a line is about, such as "GitHub team acme/platform". */
export const whoText = (b: Pick<BindingRow, 'kind' | 'value'>): string =>
  `${kindText[b.kind].name} ${b.value.trim()}`.trim()

const roles: Record<string, { name: string; may: string }> = {
  viewer: { name: 'Viewer', may: 'Reads runs, timings, tests and the diagnosis.' },
  maintainer: {
    name: 'Maintainer',
    may: 'A viewer who also exports, asks the assistant and acts on GitHub.',
  },
  admin: { name: 'Admin', may: 'Everything, these settings too.' },
  auditor: { name: 'Auditor', may: 'Reads the audit log, the policy and compliance, and no run.' },
}

/** The name of a role as a person reads it. */
export const roleName = (role: string): string => own(roles, role)?.name ?? role

/** What a role allows, in one sentence; empty for a role that is not known here. */
export const roleMay = (role: string): string => own(roles, role)?.may ?? ''

/** The tag of a role: the one that may do everything stands out. */
export const roleTone = (role: string): Tone => (role === 'admin' ? 'accent' : 'neutral')

const actions: Record<string, string> = {
  read_runs: 'Read runs',
  read_samples: 'Read CPU and memory samples',
  read_analysis: 'Read the diagnosis',
  export: 'Export',
  use_ai: 'Ask the assistant',
  act_github: 'Act on GitHub',
  admin_audit: 'Read the audit log',
  admin_access: 'Manage access',
  admin_settings: 'Change the settings',
  admin_ai: 'Set up the assistant',
  admin_erasure: 'Erase data',
}

/** What an action of the policy is, as a person reads it. */
export const actionText = (action: string): string => own(actions, action) ?? action

/** Several actions as one line of text, which begins with a capital letter once. */
export const actionsText = (all: readonly string[]): string =>
  all
    .map(actionText)
    .map((text, at) => (at === 0 ? text : `${text.slice(0, 1).toLowerCase()}${text.slice(1)}`))
    .join(', ')

const isKind = (kind: string): kind is BindingKind => Object.hasOwn(kindText, kind)

/** Where a role came from, by the name that its line has in the list. */
export const sourceText = (source: string): string => {
  const [, kind = '', value = ''] = /^binding \d+: ([a-z_]+)=(.*)$/.exec(source) ?? []
  return isKind(kind) ? whoText({ kind, value }) : source
}

/** Which repositories a line or a role reaches; an empty list is every one. */
export const reachText = (repos: readonly string[]): string =>
  repos.length === 0
    ? 'every repository'
    : repos.length === 1
      ? `only ${repos[0] ?? ''}`
      : `${repos.length} patterns`

const ownRules: Record<string, string> = {
  'default-deny': 'No rule allows this',
  'github-permission': 'GitHub does not let this person read it',
  'authorizer-error': 'The check itself failed',
  'no-policy': 'No policy is loaded',
}

/** What decided in the policy: a rule of the file by its name, a line of Access by its role, and the decisions of the server itself in words. */
export const ruleText = (rule: string, reason = ''): string => {
  const said = own(ownRules, rule)
  if (said) return reason.endsWith('GitHub App') ? 'The GitHub App of this server cannot read it' : said
  const role = /^binding-(.+)$/.exec(rule)?.[1]
  if (role) return `Role ${roleName(role)}, from a line of Access`
  return reason === '' || reason.endsWith('by rule') ? `Rule ${rule}` : `Rule ${rule}: ${reason}`
}
