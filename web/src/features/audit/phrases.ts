import { plural } from '../../lib/format'
import { own } from '../../lib/own'
import { shortRepo } from '../../lib/repo'
import type { Detail } from './detail'
import { capital, nameIn, shortId } from './names'

/** What a phrase can take its thing from: the target of the event, its detail, and the organization whose name goes without saying. */
export type About = Detail & { target: string; org: string }

export type Phrase = {
  /** What was done; `{}` is the place of the thing it was done to. */
  did: string
  /** The same for a request that was refused. */
  asked?: string
  /** The thing in general, for the filter and for an event that does not name it. */
  some?: string
  thing?: (e: About) => string
  /** The words of the filter, where one line has to hold them, when the phrase is too long for it. */
  pick?: string
}

const SYSTEM = '_system'

const TARGET = /^([^/\s#]+\/[^/\s#]+)(?:#(?:(run|pr):)?(\d+)$|#|$)/

const MANY = /^([^/\s#]+)\/\*$/

const part: Record<string, string> = { run: 'run', pr: 'pull request' }

const named = ({ target, org, fields }: About): string => {
  const owner = MANY.exec(target)?.[1]
  if (owner) return `${plural(Number(fields['repos']) || 0, 'repository', 'repositories')} of ${owner}`
  const [, repo, kind = 'run', id] = TARGET.exec(target) ?? []
  if (!repo) return target
  return id ? `${part[kind] ?? kind} ${id} of ${shortRepo(repo, org)}` : shortRepo(repo, org)
}

const field =
  (name: string) =>
  (e: About): string =>
    e.fields[name] ?? ''

const called =
  (what: string, name: (e: About) => string) =>
  (e: About): string =>
    name(e) ? `${what} ${name(e)}` : ''

const itself = (e: About): string => e.target

const plainWords = (code: string): string => code.replaceAll(/[_-]+/g, ' ').trim()

const person = (id: string): string => (id ? nameIn(id) : '')

const accountAndOwner = ({ target, fields }: About): string => {
  const { subject = '' } = fields
  return target && subject ? `${target} from the id ${shortId(subject)}` : target
}

const adminPages: readonly (readonly [path: string, words: string])[] = [
  ['/access/bindings', 'who may read what'],
  ['/access/revoke', 'the sign-out of a person'],
  ['/access/links', 'the linked GitHub accounts'],
  ['/access/release', 'the release of a GitHub account'],
  ['/access/resolve', 'the check of a person'],
  ['/service-accounts', 'the service accounts'],
  ['/tokens', 'the tokens of everyone'],
  ['/access', 'Access in the settings'],
]

const adminPage = ({ target }: About): string =>
  adminPages.find(([path]) => target.includes(path))?.[1] ?? 'Access in the settings'

const settingOf: Record<string, string> = {
  repos: 'the followed repositories',
  polling: 'how often GitHub is asked',
  history_runs: 'how many earlier runs are compared',
  org_scope: 'the organizations that are shown',
  cost: 'the CI prices',
  retention: 'how long things are kept',
  thresholds: 'the numbers of the detectors',
  disable: 'which detectors are on',
  detectors: 'the detectors',
  rules: 'the rules',
  sinks: 'the destinations of alerts',
  github: 'the connection to GitHub',
  extensions: 'the extensions',
}

const oneOf: Record<string, string> = {
  detectors: 'the detector',
  rules: 'the rule',
  sinks: 'the destination',
}

const settingWords = (key: string): string => {
  const [group = '', name = ''] = key.replace(/^general\./, '').split('.')
  const one = name ? own(oneOf, group) : undefined
  return one ? `${one} ${name}` : (own(settingOf, group) ?? plainWords(key))
}

/** The settings behind the keys the server writes, each once: two by name, then how many more. */
export const settingsText = (keys: string): string => {
  const all = [
    ...new Set(
      keys
        .split(/[,\s]+/)
        .filter(Boolean)
        .map(settingWords),
    ),
  ]
  if (all.length < 3) return all.join(' and ')
  return `${all.slice(0, 2).join(', ')} and ${all.length - 2} more`
}

const A_SETTING = 'a setting'
const A_PERSON = 'a person'
const AN_EXTENSION = 'an extension'
const A_TOKEN = 'a token'
const AN_ACCOUNT = 'a service account'
const THE_LOG = 'the audit log'

const looked: Record<string, Phrase> = {
  read_runs: { did: 'opened the runs of {}', asked: 'asked for the runs of {}' },
  read_samples: {
    did: 'opened the CPU and memory of {}',
    asked: 'asked for the CPU and memory of {}',
    pick: 'Opened the CPU and memory',
  },
  read_analysis: {
    did: 'opened the findings of {}',
    asked: 'asked for the findings of {}',
    pick: 'Opened the findings',
  },
  read_source: { did: 'read the code of {}', asked: 'asked for the code of {}' },
  export: { did: 'downloaded data of {}', asked: 'asked for a download of {}' },
  use_ai: {
    did: 'asked the assistant about {}',
    asked: 'wanted to ask the assistant about {}',
    pick: 'Asked about a repository',
  },
  'ai.turn': { did: 'asked the assistant a question' },
  'mcp.read': {
    did: 'read {} through an AI client',
    asked: 'asked for {} through an AI client',
    pick: 'Read through an AI client',
  },
  'mcp.tool_call': {
    did: 'let an assistant {}',
    some: 'look something up',
    thing: (e) => plainWords(e.target),
    pick: 'Let an assistant look things up',
  },
  'e2e.download': {
    did: 'downloaded {}',
    some: 'a file of a browser test',
    thing: (e) => `a ${e.fields['kind'] || 'file'} of ${named(e)}`,
    pick: 'Downloaded a test file',
  },
  'e2e.replay': { did: 'watched a replay of {}' },
  admin_audit: {
    did: 'opened {}',
    asked: 'asked for {}',
    some: THE_LOG,
    thing: ({ target, org }) => {
      if (target === SYSTEM || target === '') return 'Security in the settings'
      return target.toLowerCase() === org.toLowerCase() ? THE_LOG : `${THE_LOG} of ${target}`
    },
  },
  admin_access: { did: 'opened {}', asked: 'asked for {}', some: 'Access in the settings', thing: adminPage },
  admin_settings: {
    did: 'opened {}',
    asked: 'asked for {}',
    some: 'the settings',
    thing: (e) =>
      e.target === 'metrics'
        ? 'the metrics of this server'
        : e.target.includes('/')
          ? `the settings of ${named(e)}`
          : 'the settings',
  },
  admin_ai: {
    did: 'opened the settings of the assistant',
    asked: 'asked for the settings of the assistant',
    pick: 'Opened the assistant settings',
  },
  admin_erasure: { did: 'opened the page that erases data', asked: 'asked to erase data' },
  'audit.export': { did: `downloaded ${THE_LOG}` },
  'access.resolve': {
    did: 'checked what {} may read',
    some: A_PERSON,
    thing: (e) => person(field('login')(e)),
  },
  'policy.check': { did: 'tried the policy' },
}

const signedIn: Record<string, Phrase> = {
  login: { did: 'signed in' },
  'login.failed': { did: 'could not sign in' },
  'login.denied': { did: 'signed in but has no access here' },
  link: { did: 'linked the GitHub account {}', some: 'of a person', pick: 'Linked a GitHub account' },
  'link.refused': {
    did: 'could not link the GitHub account {}',
    some: 'of a person',
    pick: 'Could not link a GitHub account',
  },
  'access.release': {
    did: 'released the GitHub account {}',
    some: 'of a person',
    thing: accountAndOwner,
    pick: 'Released a GitHub account',
  },
  logout: { did: 'signed out' },
  'logout.provider': {
    did: 'was signed out by the sign-in provider',
    pick: 'Was signed out by the provider',
  },
  'logout.refused': {
    did: 'sent a sign-out that this server does not trust',
    pick: 'Sent an untrusted sign-out',
  },
  'session.revoked': { did: 'was signed out by this server' },
  'session.rotated': { did: 'got another role while signed in' },
  'access.revoke': { did: 'signed {} out', some: A_PERSON, thing: (e) => person(e.target) },
  'ratelimit.auth': { did: 'tried to sign in too often' },
}

type Thing = Pick<Phrase, 'some' | 'thing'>

const account: Thing = { some: AN_ACCOUNT, thing: called('the service account', itself) }
const token: Thing = { some: A_TOKEN, thing: called('the token', field('name')) }
const extension: Thing = { some: AN_EXTENSION, thing: called('the extension', itself) }
const dashboard: Thing = { some: 'a shared dashboard', thing: called('the shared dashboard', itself) }

const changed: Record<string, Phrase> = {
  'settings.update': { did: 'changed {}', some: A_SETTING, thing: (e) => settingsText(e.head) },
  'settings.rollback': {
    did: 'went back to an earlier version of {}',
    some: A_SETTING,
    thing: (e) => settingsText(e.fields['key'] ?? ''),
    pick: 'Went back to earlier settings',
  },
  'settings.file': {
    did: 'read {} from the changed configuration file',
    some: 'the settings',
    thing: (e) => settingsText(e.fields['keys'] ?? ''),
    pick: 'Read the changed configuration',
  },
  'settings.ingest_token.rotate': { did: 'replaced the token of the sampler' },
  'settings.cache.clear': {
    did: 'cleared the answers that this server keeps',
    pick: 'Cleared the kept answers',
  },
  'settings.sink.test': {
    did: 'sent a test message to {}',
    some: 'a destination',
    pick: 'Sent a test message',
  },
  'preferences.update': {
    did: 'changed their favourites or their display',
    pick: 'Changed their own display',
  },
  share_dashboards: {
    did: 'was allowed to change {}',
    asked: 'wanted to change {}',
    ...dashboard,
    pick: 'Was allowed to share dashboards',
  },
  'dashboard.share': {
    did: 'shared {} with everybody',
    some: 'a dashboard',
    thing: called('the dashboard', itself),
  },
  'dashboard.update': { did: 'changed {}', ...dashboard },
  'dashboard.delete': { did: 'deleted {}', ...dashboard },
  'ai.settings.update': {
    did: 'changed the settings of the assistant',
    pick: 'Changed the assistant settings',
  },
  'ai.conversation.delete': {
    did: 'deleted a conversation with the assistant',
    pick: 'Deleted a conversation',
  },
  'access.bindings.replace': { did: 'changed who may read what' },
  'access.bindings.refused': {
    did: 'could not change who may read what',
    pick: 'Could not change who reads what',
  },
  'serviceaccount.create': { did: 'made {}', ...account },
  'serviceaccount.update': { did: 'changed {}', ...account },
  'serviceaccount.delete': { did: 'removed {}', ...account },
  'token.create': { did: 'made {}', ...token },
  'token.revoke': { did: 'revoked {}', ...token },
  'extension.switch': {
    did: 'switched {}',
    some: 'an extension on or off',
    thing: (e) => `the extension ${e.target} ${e.fields['enabled'] === 'false' ? 'off' : 'on'}`,
  },
  'extension.reload': {
    did: 'read the folder of the extensions again',
    pick: 'Read the extensions again',
  },
  'extension.load': { did: 'loaded {}', ...extension },
  'extension.change': { did: 'took the new files of {}', ...extension, pick: 'Updated an extension' },
  'extension.remove': { did: 'dropped {}', ...extension },
  'extension.broken': { did: 'could not read {}', ...extension },
  'extension.refuse': { did: 'did not load {}', ...extension },
  'extension.off': { did: 'left {} off', ...extension },
  'flaky.quarantine': {
    did: 'set {} aside',
    some: 'a flaky test',
    thing: (e) => `the test ${field('test')(e)} of ${named(e)}`,
  },
  'flaky.unquarantine': {
    did: 'let {} count again',
    some: 'a test that was set aside',
    thing: (e) => `the test ${field('test')(e)} of ${named(e)}`,
    pick: 'Let a test count again',
  },
  'webhook.setup': { did: 'asked GitHub to send the events of {}', pick: 'Asked GitHub for the events' },
  'webhook.setup.done': { did: 'set up the events of {}' },
  'webhook.setup.failed': { did: 'could not set up the events of {}', pick: 'Could not set up the events' },
  'webhook.verify': { did: 'checked the events of {}', pick: 'Checked the events' },
  'database.restore': { did: 'brought the database back from a backup', pick: 'Restored the database' },
  'database.behind': {
    did: 'signed everybody out, because its database may be from a backup',
    pick: 'Signed everybody out',
  },
}

const erased = (what: string, thing?: Phrase['thing']): Record<string, Phrase> => {
  const at = { some: what, ...(thing ? { thing } : {}) }
  return {
    preview: { did: 'counted what erasing {} would delete', ...at, pick: `Counted data of ${what}` },
    start: { did: 'began to erase {}', ...at },
    done: { did: 'erased {}', ...at },
    failed: { did: 'could not finish erasing {}', ...at, pick: `Could not erase ${what}` },
  }
}

const under = (scope: string, phrases: Record<string, Phrase>): Record<string, Phrase> =>
  Object.fromEntries(Object.entries(phrases).map(([name, p]) => [`${scope}.${name}`, p]))

const erasures: Record<string, Phrase> = {
  ...under(
    'erasure.user',
    erased(A_PERSON, () => A_PERSON),
  ),
  ...under('erasure.repo', erased('a repository')),
  ...under('erasure.org', erased('an organization')),
  'retention.sweep': { did: 'deleted what was older than it keeps', pick: 'Deleted what was too old' },
}

const RUN = 'a run'
const PULL = 'a pull request'

/** What is asked of GitHub, as it is asked and as it is done; `short` says both in the filter. */
type Act = { to: string; past: string; some?: string; short: readonly [to: string, past: string] }

const sent = (name: string, { to, past, some, short }: Act): Record<string, Phrase> => {
  const what = some ? { some } : {}
  return {
    [name]: { did: `asked GitHub to ${to}`, ...what, pick: `Asked to ${short[0]}` },
    [`${name}.done`]: { did: past, ...what, pick: short[1] },
    [`${name}.failed`]: { did: `could not ${to}`, ...what, pick: `Could not ${short[0]}` },
    [`${name}.denied`]: {
      did: `was not allowed to ${to}`,
      ...what,
      ...(some ? { thing: (e) => (e.target ? `${some} of ${named(e)}` : some) } : {}),
      pick: `May not ${short[0]}`,
    },
  }
}

const onGitHub: Record<string, Phrase> = {
  act_github: {
    did: 'was allowed to act on {} at GitHub',
    asked: 'wanted to act on {} at GitHub',
    pick: 'Was allowed to act on GitHub',
  },
  ...sent('github.rerun', {
    to: 'start {} again',
    past: 'started {} again',
    some: RUN,
    short: ['start a run again', 'Started a run again'],
  }),
  ...sent('github.rerun_failed', {
    to: 'start the failed jobs of {} again',
    past: 'started the failed jobs of {} again',
    some: RUN,
    short: ['start failed jobs again', 'Started failed jobs again'],
  }),
  ...sent('github.cancel', {
    to: 'stop {}',
    past: 'stopped {}',
    some: RUN,
    short: ['stop a run', 'Stopped a run'],
  }),
  ...sent('github.dispatch', {
    to: 'start a workflow of {}',
    past: 'started a workflow of {}',
    short: ['start a workflow', 'Started a workflow'],
  }),
  ...sent('github.pr.merge', {
    to: 'merge {}',
    past: 'merged {}',
    some: PULL,
    short: ['merge a pull request', 'Merged a pull request'],
  }),
  ...sent('github.pr.approve', {
    to: 'approve {}',
    past: 'approved {}',
    some: PULL,
    short: ['approve a pull request', 'Approved a pull request'],
  }),
}

const turnedAway: Record<string, Phrase> = {
  'authz.unauthenticated': { did: 'asked for {} without signing in', pick: 'Asked without signing in' },
  'authz.repo-not-allowed': {
    did: 'asked for {}, which this server does not follow',
    pick: 'Asked for an unknown repository',
  },
  'authz.metrics': {
    did: 'asked for the metrics without the right token',
    pick: 'Asked for metrics, wrong token',
  },
  'token.denied': { did: 'used a token that may not do this' },
  'ratelimit.request': { did: 'asked too often' },
  'csrf.denied': { did: 'sent a change from another site' },
  'ingest.denied': {
    did: 'sent measurements that were not taken',
    pick: 'Sent measurements, not taken',
  },
  'timings.denied': {
    did: 'asked for the times of the tests with a token of a job',
    pick: 'Asked for the times of tests',
  },
  'mcp.report.denied': { did: 'sent a report with a wrong token' },
  'webhook.denied': {
    did: 'sent an event with a wrong signature',
    pick: 'Sent an event, wrong signature',
  },
  'scim.denied': {
    did: 'came as the directory with a wrong token',
    pick: 'Directory with a wrong token',
  },
  'ai.denied': { did: 'got no answer from the assistant' },
  'ai.budget': {
    did: 'reached the limit of the assistant for the day',
    pick: 'Reached the limit of the day',
  },
}

const member: Thing = { some: A_PERSON, thing: (e) => person(field('userName')(e)) }
const group: Thing = { some: 'a group', thing: called('the group', field('displayName')) }

const told: Record<string, Phrase> = {
  'webhook.workflow_run': { did: 'said that {} moved', some: RUN },
  'webhook.workflow_job': { did: 'said that a job of {} moved', some: RUN },
  'webhook.check_run': { did: 'said that a check of {} moved', some: RUN },
  'webhook.repository': { did: 'said that a repository changed' },
  'webhook.member': {
    did: 'said that somebody may read more or less',
    pick: 'Somebody may read more or less',
  },
  'webhook.membership': { did: 'said that a team changed' },
  'webhook.installation_repositories': { did: 'changed what this server may read' },
  'scim.user.create': { did: 'added {}', ...member },
  'scim.user.update': { did: 'changed {}', ...member },
  'scim.user.patch': { did: 'changed {} in part', ...member },
  'scim.user.reactivate': { did: 'let {} in again', ...member },
  'scim.user.delete': { did: 'removed {}', ...member },
  'scim.deprovision': { did: 'took the access of {} away', some: A_PERSON, thing: () => A_PERSON },
  'scim.group.create': { did: 'added {}', ...group },
  'scim.group.update': { did: 'changed {}', ...group },
  'scim.group.patch': { did: 'changed {} in part', ...group },
  'scim.group.delete': { did: 'removed {}', ...group },
  'audit.stream.added': {
    did: `sends ${THE_LOG} to one more place`,
    pick: 'Sends the log to one more place',
  },
  'audit.stream.gap': {
    did: `could not send a part of ${THE_LOG}`,
    pick: 'Could not send a part of the log',
  },
}

/** Every event this server writes, in the groups of the filter. */
export const phraseGroups: readonly (readonly [title: string, phrases: Record<string, Phrase>])[] = [
  ['Looked at something', looked],
  ['Signed in or out', signedIn],
  ['Changed something', changed],
  ['Erased data', erasures],
  ['Acted on GitHub', onGitHub],
  ['Was turned away', turnedAway],
  ['Came from GitHub or the directory', told],
]

const all: Record<string, Phrase> = Object.fromEntries(
  phraseGroups.flatMap(([, phrases]) => Object.entries(phrases)),
)

/** The phrase of an event by the name the server gives it. */
export const phraseOf = (action: string): Phrase | undefined => own(all, action)

/** The thing in general: what an event is about when it does not say it. */
export const someOf = (p: Phrase): string => p.some ?? 'a repository'

/** What an event is about in words. */
export const thingOf = (p: Phrase, e: About): string => {
  const thing = (p.thing ?? named)(e).trim()
  return thing || someOf(p)
}

/** The words of an event in the filter, where no thing is named. */
export const pickText = (p: Phrase): string => p.pick ?? capital(p.did.replace('{}', someOf(p)))
