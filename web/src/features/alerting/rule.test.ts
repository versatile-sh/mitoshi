import { describe, expect, it } from 'vite-plus/test'
import {
  draftOf,
  endingOptions,
  endingText,
  freeId,
  newRule,
  ruleChanges,
  ruleConditions,
  ruleErrors,
  ruleLacks,
  ruleMistakes,
  ruleOf,
} from './rule'
import type { RuleSpec } from './types'

const rule: RuleSpec = {
  id: 'SLOW001',
  title: 'Slow lint',
  severity: 'high',
  action: 'Cache it',
  when: { step_name: 'lint', conclusion: ['failure', 'timed_out'], duration_s: '>=60', pct_of_job: '>40' },
}

describe('the form of a rule', () => {
  it('writes back the rule it read', () => {
    expect(ruleOf(draftOf(rule))).toEqual(rule)
  })

  it('leaves out an empty box', () => {
    const draft = { ...draftOf(undefined), id: ' A1 ', title: ' T ', job: '  ' }
    expect(ruleOf(draft)).toEqual({ id: 'A1', title: 'T', severity: 'medium', when: {} })
  })

  it('starts a new one with an id that is free', () => {
    expect(freeId(['RULE001', 'RULE003'])).toBe('RULE002')
    expect(newRule(['RULE001']).id).toBe('RULE002')
  })

  it('names the boxes that changed, and not a comparison without a number', () => {
    const was = draftOf(rule)
    expect(ruleChanges(was, was)).toEqual([])
    const typed = {
      ...was,
      title: 'Slow lint ',
      job: 'build',
      numbers: { ...was.numbers, queue_s: { op: '<', value: '' }, duration_s: { op: '>', value: '60' } },
    }
    expect(ruleChanges(typed, was)).toEqual(['job', 'duration_s'])
  })

  it('names a mistake before the server sees it', () => {
    expect(Object.keys(ruleMistakes({ ...draftOf(rule), id: 'slow lint' }, []))).toEqual(['id'])
    expect(ruleMistakes(draftOf(rule), ['SLOW001'])).toEqual({ id: 'Another rule has this id.' })
    expect(ruleMistakes(draftOf(rule), [])).toEqual({})
  })

  it('asks for one thing at a time, in the order of the form', () => {
    expect(ruleLacks(newRule([]))).toBe('Give the rule a name')
    expect(ruleLacks({ ...newRule([]), title: 'Slow' })).toBe('Set at least one condition')
    expect(ruleLacks(draftOf(rule))).toBe('')
  })

  it('puts a message of the server beside its box', () => {
    const errors = {
      'rules.A1.duration_s': 'no number',
      'rules.A1.step_name': 'bad pattern',
      'rules.A12.id': 'other',
      'rule.job_name': 'bad preview',
    }
    expect(ruleErrors(errors, 'rules.A1')).toEqual({ duration_s: 'no number', step: 'bad pattern' })
    expect(ruleErrors(errors, 'rule')).toEqual({ job: 'bad preview' })
    expect(ruleErrors({ 'rules.A1': 'too many rules' }, 'rules.A1')).toEqual({ rule: 'too many rules' })
    const pattern = 'job_name is not a valid regular expression: error parsing regexp: missing closing )'
    expect(ruleErrors({ 'rule.job_name': pattern }, 'rule')).toEqual({
      job: 'This is not a valid regular expression: missing closing )',
    })
  })
})

describe('a rule in words', () => {
  it('has one line for each condition that is set', () => {
    expect(ruleConditions(rule).map((c) => `${c.label}: ${c.value}`)).toEqual([
      'Name of the step: lint',
      'How it ended: Failed or Timed out',
      'Time it takes: at least 60 seconds',
      'Share of its job: above 40%',
    ])
  })

  it('offers the ends a run can have, and the one a file asks for already', () => {
    const texts = (current: string) => endingOptions(current).map((o) => o.text)
    expect(texts('')).toEqual(['In any way', 'Failed', 'Timed out', 'Cancelled', 'Succeeded', 'Neutral'])
    expect(texts('failure')).toHaveLength(6)
    expect(texts('failure, action_required').at(-1)).toBe('Failed or action required')
    expect(endingText('')).toBe('')
  })
})
