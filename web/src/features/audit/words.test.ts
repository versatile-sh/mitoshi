import { describe, expect, it } from 'vite-plus/test'
import { count } from '../../lib/format'
import type { AuditEntry } from './derive'
import { phraseGroups, pickText } from './phrases'
import { event } from './testData'
import { outcomeOf, sentenceOf, whoOf, whyOf } from './words'

const said = (over: Partial<AuditEntry>, org = 'acme'): string => {
  const { who, did, thing, after } = sentenceOf(event(over), org)
  return `${who} ${did}${thing}${after}`
}

describe('who did it', () => {
  it.each([
    ['a login behind the id of its provider', 'gh|1001/ana', 'Ana'],
    ['an address', 'okta|7/carla@example.com', 'Carla'],
    ['an id without a login', '00u8c1', 'The account 00u8c1'],
    ['a long id without a login', '8f14e45f-ceea-467f-9a2e-1b2c3d4e5f60', 'The account 8f14e45f-c…'],
    ['a service account', 'sa:nightly', 'The service account nightly'],
    ['an erased person', 'erased:9f2c61d08a7b3e55', 'An erased person'],
    ['the server', 'system', 'This server'],
    ['a stranger', '', 'Somebody'],
    ['a name of the prototype', 'constructor', 'Constructor'],
  ])('names %s', (_, actor, name) => {
    expect(whoOf({ actor })).toBe(name)
  })

  it('uses the address that the server adds to an id', () => {
    expect(whoOf({ actor: '00u8c1', name: 'carla@acme.com' })).toBe('Carla')
  })
})

describe('the sentence of an event', () => {
  it.each<[string, Partial<AuditEntry>, string]>([
    ['a read', { action: 'read_runs', decision: 'allow' }, 'Ana opened the runs of payments'],
    ['a refused read', { action: 'read_runs', decision: 'deny' }, 'Ana asked for the runs of payments'],
    [
      'a page over many repositories',
      {
        action: 'read_runs',
        decision: 'allow',
        target: 'acme/*',
        detail: 'allow rule=default-read reason=role viewer repos=1940 page=fleet/runs req=9f ip=10.0.0.7',
      },
      `Ana opened the runs of ${count(1940)} repositories of acme`,
    ],
    [
      'a changed setting',
      { action: 'settings.update', target: 'settings', detail: 'retention digest=a1' },
      'Ana changed how long things are kept',
    ],
    [
      'several changed settings',
      {
        action: 'settings.update',
        target: 'settings',
        detail: 'rules.SLOW-LINT,sinks.slack,general.repos digest=a1',
      },
      'Ana changed the rule SLOW-LINT, the destination slack and 1 more',
    ],
    [
      'a dashboard for everybody',
      { action: 'dashboard.share', target: 'team-status', detail: 'panels=5' },
      'Ana shared the dashboard team-status with everybody',
    ],
    [
      'a dashboard somebody may not change',
      { action: 'share_dashboards', target: 'team-status', decision: 'deny' },
      'Ana wanted to change the shared dashboard team-status',
    ],
    [
      'a sign-out of somebody else',
      { action: 'access.revoke', target: 'gh|1002/bruno' },
      'Ana signed Bruno out',
    ],
    [
      'a released account',
      {
        action: 'access.release',
        target: 'bruno-dev',
        detail: 'issuer=https://id.acme.com subject="f3a1c2d4-6b7e-4f80-9a1b-2c3d4e5f6a7b"',
      },
      'Ana released the GitHub account bruno-dev from the id f3a1c2d4-6…',
    ],
    [
      'an account that the command released',
      {
        actor: 'operator',
        action: 'access.release',
        target: 'ana-dev',
        detail: 'issuer=https://id.acme.com subject="00u1" via=command',
      },
      'An operator released the GitHub account ana-dev from the id 00u1',
    ],
    [
      'a run at GitHub',
      { action: 'github.rerun.done', target: 'acme/payments#run:512' },
      'Ana started run 512 of payments again',
    ],
    [
      'an extension',
      { action: 'extension.switch', target: 'google-chat', detail: 'enabled=false digest=57' },
      'Ana switched the extension google-chat off',
    ],
    [
      'an extension that was loaded',
      { actor: 'system', action: 'extension.load', target: 'google-chat', detail: '' },
      'This server loaded the extension google-chat',
    ],
    [
      'a backup that the command brought back',
      {
        actor: 'operator',
        action: 'database.restore',
        target: 'database',
        detail:
          'backup="mitoshi-20261219T021700Z" sessions_ended=4 tokens_revoked=0 tokens_kept=2 via=command',
      },
      'An operator brought the database back from a backup',
    ],
    [
      'a database that somebody else brought back',
      { actor: 'system', action: 'database.behind', target: 'database', detail: 'reason=no_server_for_long' },
      'This server signed everybody out, because its database may be from a backup',
    ],
    ['a sign-in', { action: 'login', target: '' }, 'Ana signed in'],
    [
      'an event that does not name its thing',
      { action: 'token.create', target: '7', detail: '' },
      'Ana made a token',
    ],
    ['an event this page does not know', { action: 'new.thing', target: 'x' }, 'Ana new.thing x'],
  ])('says %s', (_, over, text) => {
    expect(said(over)).toBe(text)
  })

  it('keeps the owner of a repository of another organization', () => {
    expect(said({ action: 'read_runs', decision: 'allow' }, 'other')).toBe(
      'Ana opened the runs of acme/payments',
    )
  })

  it('names the organization of the log only when it is another one', () => {
    const read = { action: 'admin_audit', decision: 'allow', target: 'acme' } as const
    expect(said(read)).toBe('Ana opened the audit log')
    expect(said(read, 'other')).toBe('Ana opened the audit log of acme')
  })
})

describe('the filter', () => {
  it('offers every event once, in words and never with an open place', () => {
    const all = phraseGroups.flatMap(([, phrases]) => Object.entries(phrases))
    expect(new Set(all.map(([action]) => action)).size).toBe(all.length)
    const texts = all.map(([, p]) => pickText(p))
    expect(texts.filter((t) => t.includes('{}') || !/^[A-Z]/.test(t))).toEqual([])
    expect(new Set(texts).size).toBe(texts.length)
  })

  it('says every event in words that fit one line of its list', () => {
    const texts = phraseGroups.flatMap(([, phrases]) => Object.values(phrases).map(pickText))
    expect(texts.filter((t) => t.length > 33)).toEqual([])
  })

  it('names the kind of a thing once', () => {
    const texts = phraseGroups.flatMap(([, phrases]) => Object.values(phrases).map(pickText))
    expect(texts.filter((t) => /\bthe (\w+) an? \1\b/.test(t))).toEqual([])
  })
})

describe('why it was so', () => {
  it.each<[string, Partial<AuditEntry>, string]>([
    [
      'a rule with its reason',
      {
        decision: 'deny',
        detail: 'deny rule=infra only reason=user is not in group platform req=9f ip=10.0.0.7',
      },
      'Rule infra only: user is not in group platform',
    ],
    [
      'the reason of an entry for many repositories without its numbers',
      { decision: 'allow', detail: 'allow rule=open reason=role viewer repos=940 page=fleet/runs req=9f' },
      'Rule open: role viewer',
    ],
    [
      'the rule alone, when the reason says no more',
      { decision: 'allow', detail: 'allow rule=engineering reason=allowed by rule' },
      'Rule engineering',
    ],
    [
      'that it was read for somebody without an account',
      { decision: 'allow', detail: 'allow via=github-app rule=open reason=role viewer' },
      'Rule open: role viewer, read through the GitHub App',
    ],
    [
      'that a token did it',
      {
        decision: 'allow',
        detail: 'allow rule=binding-viewer reason=allowed by rule via=token token=t1 req=9f',
      },
      'Role Viewer, from a line of Access, with an API token',
    ],
    [
      'that nothing allows it',
      { decision: 'deny', detail: 'deny rule=default-deny reason=no rule allows this' },
      'No rule allows this',
    ],
    [
      'a code',
      { action: 'login.failed', detail: 'provider=okta reason=nonce_mismatch' },
      'The answer belongs to another sign-in',
    ],
    ['a code it does not know', { action: 'login.failed', detail: 'reason=some_new_code' }, 'Some new code'],
    [
      'how a server noticed a restored database',
      {
        action: 'database.behind',
        detail: 'reason=older_than_this_server until=2026-12-19T02:17:00Z sessions_ended=4',
      },
      'It is older than what this server had written to it',
    ],
    ['nothing, when all went well', { action: 'settings.sink.test', detail: 'outcome=ok status=200' }, ''],
  ])('says %s', (_, over, text) => {
    expect(whyOf(event(over))).toBe(text)
  })

  it.each<[string, Partial<AuditEntry>, string]>([
    ['a refused read', { decision: 'deny' }, 'Refused'],
    ['a wrong token', { action: 'webhook.denied' }, 'Refused'],
    ['a sign-in that failed', { action: 'login.failed' }, 'Failed'],
    [
      'a test message that did not arrive',
      { action: 'settings.sink.test', detail: 'outcome=failed status=404' },
      'Failed',
    ],
    ['an allowed read', { decision: 'allow' }, ''],
  ])('marks %s', (_, over, tag) => {
    expect(outcomeOf(event(over))).toBe(tag)
  })
})
