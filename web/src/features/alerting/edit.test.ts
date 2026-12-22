import { describe, expect, it } from 'vite-plus/test'
import { draftText, effectText, sumOf, unjudgedText } from './effect'
import { draftOf, freeId, ruleErrors, ruleOf } from './rule'
import { freeName, sinkDraft, sinkErrors, sinkOf } from './sink'
import type { AlertSink, RuleSpec } from './types'

describe('what a detector says about the last runs', () => {
  it('counts the runs it flags among the ones it could judge', () => {
    expect(sumOf([2, 0, null, 1])).toEqual({ runs: 4, judged: 3, flagged: 2 })
    expect(effectText([2, 0, 0, 1])).toBe('Flags 2 of the last 4 runs')
    expect(effectText([2, 0, null, 1])).toBe('Flags 2 of 3 runs')
    expect(unjudgedText([2, 0, null, 1])).toBe('1 run without samples or enough earlier runs is left out')
    expect(unjudgedText([2, 0])).toBe('')
  })

  it('compares a draft with what is in force', () => {
    expect(draftText([1, 1, 1], [0, 0, 1])).toBe('Would flag 3 of the last 3 runs, 1 now')
    expect(draftText([1, 0], [0, 1])).toBe('Would flag 1 of the last 2 runs')
  })

  it('says when there is nothing to judge', () => {
    expect(effectText([])).toBe('No finished run to try it on yet')
    expect(draftText([null, null], undefined)).toBe('The last runs do not hold what it reads')
  })
})

describe('the form of a rule', () => {
  const rule: RuleSpec = {
    id: 'SLOW001',
    title: 'Slow lint',
    severity: 'high',
    action: 'Cache it',
    when: { step_name: 'lint', conclusion: ['failure', 'timed_out'], duration_s: '>=60', pct_of_job: '>40' },
  }

  it('writes back the rule it read', () => {
    expect(ruleOf(draftOf(rule))).toEqual(rule)
  })

  it('leaves out an empty box', () => {
    const draft = { ...draftOf(undefined), id: ' A1 ', title: ' T ', job: '  ' }
    expect(ruleOf(draft)).toEqual({ id: 'A1', title: 'T', severity: 'medium', when: {} })
  })

  it('finds an id that is free', () => {
    expect(freeId(['RULE001', 'RULE003'])).toBe('RULE002')
  })

  it('puts a message of the server beside its box', () => {
    const errors = {
      'rules.A1.duration_s': 'no number',
      'rules.A1.step_name': 'bad pattern',
      'rules.A12.id': 'other',
    }
    expect(ruleErrors(errors, 'A1')).toEqual({ duration_s: 'no number', step: 'bad pattern' })
  })
})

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
})
