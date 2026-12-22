import { describe, expect, it } from 'vite-plus/test'
import { microUsd } from '../../lib/format'
import {
  changedFields,
  draftErrors,
  draftOf,
  isStale,
  modelChoice,
  modelChoices,
  readAiDoc,
  reachesAll,
  tenantParam,
  toPut,
  usdText,
} from './aiModel'

const body = {
  tenant: 'acme',
  version: 3,
  digest: 'abc',
  setting: {
    enabled: true,
    provider: 'anthropic',
    model: 'm-big',
    classes: ['findings', 'run_metadata'],
    budgets: { user_day_micro_usd: 2_000_000, tenant_day_micro_usd: 0 },
    retention_days: 30,
    audit_content: 'digest',
  },
  operator: {
    enabled: true,
    providers: [
      { id: 'anthropic', kind: 'anthropic', locality: 'external', models: ['m-big', 'm-small'] },
      { id: 'ollama', kind: 'openai', locality: 'private', models: ['llama'] },
      { kind: 'broken' },
    ],
    default: { provider: 'anthropic', model: 'm-small', fast_model: 'm-small', effort: 'medium' },
    budgets: { user_day_micro_usd: 5_000_000, tenant_day_micro_usd: 50_000_000 },
    limits: {
      max_tool_calls: 8,
      turn_seconds: 60,
      max_turn_tokens: 4000,
      requests_per_minute: 10,
      active_turns: 2,
    },
  },
  classes: ['run_metadata', 'findings', 'diagnostics', 'log_excerpts', 'samples'],
  retention_days: { default: 30, max: 365 },
}

describe('readAiDoc', () => {
  it('reads the setting, the operator ceiling and the retention bounds', () => {
    const doc = readAiDoc(body)
    expect(doc?.tenant).toBe('acme')
    expect(doc?.version).toBe(3)
    expect(doc?.setting).toEqual({
      enabled: true,
      provider: 'anthropic',
      model: 'm-big',
      classes: ['findings', 'run_metadata'],
      userDayMicroUsd: 2_000_000,
      tenantDayMicroUsd: 0,
      retentionDays: 30,
      audit: 'digest',
    })
    expect(doc?.operator.providers.map((p) => p.id)).toEqual(['anthropic', 'ollama'])
    expect(doc?.operator.maxToolCalls).toBe(8)
    expect(doc?.operator.tenantDayMicroUsd).toBe(50_000_000)
    expect(doc?.retentionMax).toBe(365)
  })

  it('returns null for a body that is not a setting', () => {
    expect(readAiDoc(null)).toBeNull()
    expect(readAiDoc({ tenant: 'x' })).toBeNull()
  })

  it('reads a missing operator block as an operator that is off', () => {
    expect(readAiDoc({ version: 0, setting: {} })?.operator.enabled).toBe(false)
  })
})

describe('draft and put', () => {
  const doc = readAiDoc(body)
  if (doc === null) throw new Error('fixture')

  it('shows an uncapped budget as empty and a capped one in dollars', () => {
    expect(usdText(0)).toBe('')
    expect(usdText(2_500_000)).toBe('2.5')
    expect(draftOf(doc.setting).tenantUsd).toBe('')
    expect(draftOf(doc.setting).userUsd).toBe('2')
  })

  it('builds the exact strict body the server accepts, with micro-dollars and classes in canonical order', () => {
    expect(toPut(3, draftOf(doc.setting))).toEqual({
      version: 3,
      setting: {
        enabled: true,
        provider: 'anthropic',
        model: 'm-big',
        classes: ['run_metadata', 'findings'],
        budgets: { user_day_micro_usd: 2_000_000, tenant_day_micro_usd: 0 },
        retention_days: 30,
        audit_content: 'digest',
      },
    })
    expect(Object.keys(toPut(3, draftOf(doc.setting)) ?? {})).toEqual(['version', 'setting'])
  })

  it('converts dollars with decimals to whole micro-dollars', () => {
    expect(toPut(1, { ...draftOf(doc.setting), userUsd: '0.0015' })?.setting.budgets.user_day_micro_usd).toBe(
      1500,
    )
  })

  it('refuses a field that does not parse', () => {
    expect(toPut(1, { ...draftOf(doc.setting), userUsd: 'abc' })).toBeNull()
    expect(toPut(1, { ...draftOf(doc.setting), userUsd: '-1' })).toBeNull()
    expect(toPut(1, { ...draftOf(doc.setting), retention: '1.5' })).toBeNull()
    expect(toPut(1, { ...draftOf(doc.setting), retention: '' })).toBeNull()
  })

  it('names the fields that differ from the saved setting, whatever way they are written', () => {
    const draft = draftOf(doc.setting)
    expect(changedFields(doc, draft)).toEqual([])
    expect(changedFields(doc, { ...draft, classes: draft.classes.toReversed(), userUsd: '2.0' })).toEqual([])
    expect(changedFields(doc, { ...draft, enabled: false, classes: ['findings'], retention: 'x' })).toEqual([
      'enabled',
      'classes',
      'retention',
    ])
  })

  it('says what is wrong with a number before it is sent', () => {
    const draft = draftOf(doc.setting)
    expect(draftErrors(doc, draft)).toEqual({})
    expect(draftErrors(doc, { ...draft, userUsd: 'abc' }).userUsd).toContain('US dollars')
    expect(draftErrors(doc, { ...draft, userUsd: '9999' }).userUsd).toContain('At most')
    expect(draftErrors(doc, { ...draft, retention: '0' }).retention).toContain('From 1 to')
    expect(draftErrors(doc, { ...draft, provider: '', model: '' }).model).toBe(
      'Choose the model that answers.',
    )
    expect(draftErrors(doc, { ...draft, enabled: false, provider: '', model: '' })).toEqual({})
  })
})

describe('provider helpers', () => {
  const doc = readAiDoc(body)
  if (doc === null) throw new Error('fixture')

  it('knows that a private provider receives every data class', () => {
    expect(reachesAll(doc.operator, 'ollama')).toBe(true)
    expect(reachesAll(doc.operator, 'anthropic')).toBe(false)
    expect(reachesAll(doc.operator, 'nobody')).toBe(false)
  })

  it('offers every model under the name of its provider', () => {
    const choices = modelChoices(doc.operator)
    expect(choices.map((c) => c.value)).toContain('anthropic / m-big')
    expect(choices.find((c) => c.value === 'ollama / llama')).toMatchObject({
      provider: 'ollama',
      model: 'llama',
    })
    expect(modelChoice('', '')).toBe('')
  })
})

describe('text helpers', () => {
  it('shows micro-dollars as dollars, with more decimals under a cent', () => {
    expect(microUsd(5_000_000)).toBe('$5.00')
    expect(microUsd(1500)).toBe('$0.0015')
    expect(microUsd(0)).toBe('$0.00')
  })

  it('asks for no tenant when the portal is on the local page, and lowercases an organization', () => {
    expect(tenantParam('Acme', 'local')).toBe('acme')
    expect(tenantParam('local', 'local')).toBe('')
    expect(tenantParam('', 'local')).toBe('')
  })

  it('tells a stale write from another conflict by its detail', () => {
    expect(isStale(409, 'the setting changed since you loaded it; reload and retry')).toBe(true)
    expect(isStale(409, 'the operator has not enabled the assistant')).toBe(false)
    expect(isStale(422, 'changed since')).toBe(false)
  })
})
