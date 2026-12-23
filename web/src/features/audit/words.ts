import { own } from '../../lib/own'
import { ruleText } from '../access/words'
import type { AuditEntry } from './derive'
import { readDetail } from './detail'
import { capital, nameIn } from './names'
import { phraseOf, thingOf } from './phrases'

const others: Record<string, string> = {
  '': 'Somebody',
  anonymous: 'Somebody',
  system: 'This server',
  _system: 'This server',
  local: 'This machine',
  github: 'GitHub',
  scim: 'The directory',
  operator: 'An operator',
}

/** Who did it, as a sentence begins with it: the name of a person, or what stands in for one. */
export const whoOf = ({ actor, name }: Pick<AuditEntry, 'actor' | 'name'>): string => {
  const other = own(others, actor)
  if (other) return other
  if (actor.startsWith('erased:')) return 'An erased person'
  return actor.startsWith('sa:') ? `The service account ${actor.slice(3)}` : capital(nameIn(name ?? actor))
}

const reasons: Record<string, string> = {
  without_github: 'The line opens a repository that this person cannot read',
  repository_not_allowed: 'This server does not follow the repository',
  repository_mismatch: 'The token belongs to another repository',
  invalid_token: 'The token is not valid',
  invalid_oidc_token: 'The token of the job is not valid',
  issuer_unreachable: 'The server cannot read the keys that GitHub signs the tokens of jobs with',
  bad_signature: 'It is signed with another secret',
  provider_unreachable: 'The provider did not answer',
  issuer_mismatch: 'The provider has another address than the one set up',
  client_refused: 'The provider does not know this server',
  code_refused: 'The provider did not take the sign-in',
  token_invalid: 'The answer of the provider is not valid',
  token_expired: 'The clocks of this server and the provider do not agree',
  nonce_mismatch: 'The answer belongs to another sign-in',
  auth_time_missing: 'The provider does not say when the person signed in',
  sign_in_too_old: 'The sign-in at the provider is too old',
  level_too_low: 'A stronger sign-in is needed, such as a second factor',
  provider_denied: 'The provider gives this person no access',
  sign_in_expired: 'It took too long, or came back in another browser',
  github_refused: 'GitHub did not finish the sign-in',
  account_blocked: 'The account is turned off',
  session_not_stored: 'The session could not be saved',
  github_account_taken: 'The account belongs to another person',
  another_github_account: 'The person is linked to another account',
  github_account_pinned: 'The policy names another account for this person',
  no_access: 'Nobody gave this person access',
  no_server_for_long: 'No server had written to it for more than ten minutes',
  older_than_this_server: 'It is older than what this server had written to it',
}

const ways: Record<string, string> = {
  'github-app': ', read through the GitHub App',
  token: ', with an API token',
  assistant: ', for the assistant',
}

/** Why it was allowed, refused or failed, as far as the log says it. */
export const whyOf = (e: AuditEntry): string => {
  const { fields } = readDetail(e.detail)
  const { rule, reason = '', via, outcome = '' } = fields
  if (e.decision) {
    const why = rule ? ruleText(rule, reason) : ''
    return why + (own(ways, via ?? '') ?? '')
  }
  const code = reason || fields['result'] || fields['code'] || outcome
  if (['', 'ok', 'unknown', 'role-change'].includes(code)) return ''
  return own(reasons, code) ?? capital(code.replaceAll(/[_-]+/g, ' '))
}

/** The word of the tag of an event that did not go through; empty for all the others. */
export const outcomeOf = (e: AuditEntry): '' | 'Refused' | 'Failed' => {
  if (e.decision === 'deny' || /denied|refuse|^authz\.|^ratelimit\.|^ai\.budget$/.test(e.action))
    return 'Refused'
  return /failed|broken/.test(e.action) || readDetail(e.detail).fields['outcome'] === 'failed' ? 'Failed' : ''
}

export type Sentence = {
  who: string
  /** What stands between the person and the thing. */
  did: string
  thing: string
  after: string
}

/** An event as a sentence in four parts. An event that has no phrase yet keeps the name the server gives it. */
export const sentenceOf = (e: AuditEntry, org: string): Sentence => {
  const who = whoOf(e)
  const phrase = phraseOf(e.action)
  if (!phrase) return { who, did: `${e.action || 'did something'} `, thing: e.target, after: '' }
  const said = e.decision === 'deny' ? (phrase.asked ?? phrase.did) : phrase.did
  const [did = '', after] = said.split('{}')
  return after === undefined
    ? { who, did, thing: '', after: '' }
    : { who, did, thing: thingOf(phrase, { ...readDetail(e.detail), target: e.target, org }), after }
}
