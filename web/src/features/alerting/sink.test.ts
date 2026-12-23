import { describe, expect, it } from 'vite-plus/test'
import {
  freeName,
  kindSecrets,
  secretNote,
  sinkChanges,
  sinkDraft,
  sinkErrors,
  sinkLacks,
  sinkMistakes,
  sinkOf,
  type SinkDraft,
} from './sink'
import type { AlertingEdit, AlertSink } from './types'

describe('the form of a sink', () => {
  const sink: AlertSink = {
    id: 'team',
    kind: 'slack',
    target: 'hooks.slack.com',
    on: ['failure', 'finding:high', 'flaky_rate:20'],
    repos: ['acme/shop'],
    url_env: 'MITOSHI_SINK_TEAM',
    url: { env: 'MITOSHI_SINK_TEAM' },
    summary: '',
    enabled: true,
    yaml: '',
  }

  it('writes back the sink it read', () => {
    expect(sinkOf(sinkDraft(sink))).toEqual({
      type: 'slack',
      on: ['failure', 'finding:high', 'flaky_rate:20'],
      repos: ['acme/shop'],
      url: { env: 'MITOSHI_SINK_TEAM' },
    })
  })

  it('sends a pasted address and never one that was not touched', () => {
    const draft = sinkDraft({ ...sink, url: { file: 'kept' }, url_env: '' })
    expect(sinkOf(draft).url).toBeUndefined()
    const pasted = { ...draft, secrets: { url: { env: '', value: ' https://hooks.example.com/x ' } } }
    expect(sinkOf(pasted).url).toEqual({ value: 'https://hooks.example.com/x' })
  })

  it('finds a name that is free', () => {
    expect(freeName('incident_io', [])).toBe('incident-io')
    expect(freeName('slack', ['slack', 'slack-2'])).toBe('slack-3')
  })

  it('puts a message of the server beside its box', () => {
    expect(sinkErrors({ 'sinks.team.url': 'needs https', 'sinks.team-2.url': 'other' }, 'team')).toEqual({
      url: 'needs https',
    })
  })

  it('counts a row once, and not a list that says the same in another order', () => {
    const was = sinkDraft(sink)
    expect(sinkChanges({ ...was, repos: ' acme/shop ', on: [...was.on] }, was)).toBe(0)
    expect(sinkChanges({ ...was, on: ['regression'], flaky: '30' }, was)).toBe(2)
  })

  it('names a mistake before the server sees it', () => {
    const draft = { ...sinkDraft(undefined), name: 'Team Hook', flaky: '250', repos: 'acme/shop storefront' }
    expect(Object.keys(sinkMistakes(draft, []))).toEqual(['name', 'flaky', 'repos'])
    expect(sinkMistakes({ ...draft, name: 'slack' }, ['slack'])['name']).toBe(
      'There is a destination with this name.',
    )
    expect(sinkMistakes({ ...draft, name: 'team', flaky: '0', repos: 'acme/*' }, ['slack'])).toEqual({})
  })
})

const draft = (over: Partial<SinkDraft>): SinkDraft => ({ ...sinkDraft(undefined), name: 'ops', ...over })

const url = (value: string, env = '') => ({ url: { value, env } })

describe('what a new sink still needs', () => {
  const paste: AlertingEdit = { paste: true, variables: [] }
  const variables: AlertingEdit = { paste: false, variables: ['MITOSHI_SINK_CHAT'] }

  it('asks for one thing at a time, in the order of the form', () => {
    expect(sinkLacks(draft({}), undefined, paste)).toBe('Paste the address of the incoming webhook')
    expect(sinkLacks(draft({}), undefined, variables)).toBe(
      'Choose a variable for the address of the incoming webhook',
    )
    expect(sinkLacks(draft({ secrets: url('https://x'), name: ' ' }), undefined, paste)).toBe(
      'Give it a name',
    )
    expect(sinkLacks(draft({ secrets: url('https://x'), on: [] }), undefined, paste)).toBe(
      'Choose when it sends',
    )
    expect(sinkLacks(draft({ secrets: url('https://x') }), undefined, paste)).toBe('')
  })

  describe('the secret that signs the messages of a webhook', () => {
    const secret = kindSecrets.webhook.find((s) => s.field === 'secret')
    if (!secret) throw new Error('a webhook signs its messages')

    it('is needed beside a pasted address', () => {
      const pasted = draft({ type: 'webhook', secrets: url('https://x') })
      expect(sinkLacks(pasted, undefined, paste)).toBe('Paste the secret that signs the messages')
      expect(secretNote(secret, pasted, undefined, paste)).toContain('Needed, because the address is pasted')
    })

    it('has a variable of its own beside an address from a variable', () => {
      const read = draft({ type: 'webhook', secrets: url('', 'MITOSHI_SINK_CHAT') })
      expect(sinkLacks(read, undefined, variables)).toBe('')
      expect(secretNote(secret, read, undefined, variables)).toBe(
        'Empty reads it from MITOSHI_SINK_CHAT_SECRET.',
      )
    })
  })
})
