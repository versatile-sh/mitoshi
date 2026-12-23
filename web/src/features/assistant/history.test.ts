import { describe, expect, it } from 'vite-plus/test'
import { readContext, readConversation, readConversationList, whereOf } from './history'

describe('readConversationList', () => {
  it('keeps the rows that have an id and reads their context', () => {
    expect(
      readConversationList({
        conversations: [
          {
            id: 'a',
            title: 'Why slow',
            context: { repo: 'o/r', run_id: 3 },
            updated_at: '2026-01-01T00:00:00Z',
          },
          { id: '', title: 'no id' },
          'junk',
          { id: 'b' },
        ],
      }),
    ).toEqual([
      { id: 'a', title: 'Why slow', context: { repo: 'o/r', run_id: 3 }, updatedAt: '2026-01-01T00:00:00Z' },
      { id: 'b', title: '', context: null, updatedAt: '' },
    ])
  })

  it('is empty for a body that is not a list', () => {
    expect(readConversationList(null)).toEqual([])
    expect(readConversationList({ conversations: 3 })).toEqual([])
  })
})

describe('whereOf', () => {
  it.each([
    ['', null],
    ['o/r', { repo: 'o/r' }],
    ['A run of o/r', { repo: 'o/r', run_id: 50312025401 }],
    ['Pull request #9 of o/r', { repo: 'o/r', pr: 9 }],
  ])('says "%s"', (words, ctx) => {
    expect(whereOf(ctx)).toBe(words)
  })
})

describe('readContext', () => {
  it('needs a repository and drops identifiers that are not positive numbers', () => {
    expect(readContext({ run_id: 1 })).toBeNull()
    expect(readContext({ repo: 'o/r', run_id: 0, job: -1, pr: 'x', attempt: 2 })).toEqual({
      repo: 'o/r',
      attempt: 2,
    })
  })
})

describe('readConversation', () => {
  const stored = {
    id: 'c1',
    context: { repo: 'o/r', run_id: 9, attempt: 1 },
    messages: [
      {
        seq: 3,
        role: 'assistant',
        model: 'm1',
        parts: [
          { type: 'text', text: 'Because of the cache.' },
          { type: 'stop', text: 'end_turn' },
        ],
      },
      { seq: 1, role: 'user', parts: [{ type: 'text', text: 'why slow?' }] },
      {
        seq: 2,
        role: 'assistant',
        parts: [{ type: 'tool_call', call_id: 'k1', tool: 'get_run', input: { url: 'u' } }],
      },
      {
        seq: 2.5,
        role: 'user',
        parts: [{ type: 'tool_result', call_id: 'k1', tool: 'get_run', is_error: false }],
      },
    ],
  }

  it('rebuilds one question with one answer whose steps keep their input but not their result', () => {
    const chat = readConversation(stored)
    expect(chat?.conversationId).toBe('c1')
    expect(chat?.context).toEqual({ repo: 'o/r', run_id: 9, attempt: 1 })
    expect(chat?.about).toBe('run id 9 of o/r')
    expect(chat?.busy).toBe(false)
    expect(chat?.messages.map((m) => m.role)).toEqual(['user', 'assistant'])
    const answer = chat?.messages[1]
    if (answer?.role !== 'assistant') throw new Error('no answer')
    expect(answer.state).toBe('done')
    expect(answer.stop).toBe('end_turn')
    expect(answer.model).toBe('m1')
    expect(answer.blocks.map((b) => b.kind)).toEqual(['tool', 'text'])
    const step = answer.blocks[0]
    expect(step?.kind === 'tool' && step.step).toMatchObject({
      callId: 'k1',
      tool: 'get_run',
      input: { url: 'u' },
      outcome: { status: 'unavailable' },
    })
  })

  it('marks a step whose stored result was an error', () => {
    const chat = readConversation({
      id: 'c',
      messages: [
        { seq: 1, role: 'user', parts: [{ type: 'text', text: 'q' }] },
        { seq: 2, role: 'assistant', parts: [{ type: 'tool_call', call_id: 'k', tool: 't', input: {} }] },
        { seq: 3, role: 'user', parts: [{ type: 'tool_result', call_id: 'k', is_error: true }] },
      ],
    })
    const answer = chat?.messages[1]
    const step = answer?.role === 'assistant' ? answer.blocks[0] : null
    expect(step?.kind === 'tool' && step.step.outcome).toMatchObject({ status: 'error' })
  })

  it('marks an answer that stored an interruption as failed', () => {
    const chat = readConversation({
      id: 'c',
      messages: [
        { seq: 1, role: 'user', parts: [{ type: 'text', text: 'q' }] },
        {
          seq: 2,
          role: 'assistant',
          parts: [
            { type: 'text', text: 'half' },
            { type: 'stop', text: 'interrupted' },
          ],
        },
      ],
    })
    const answer = chat?.messages[1]
    expect(answer?.role === 'assistant' && answer.failure).toEqual({ kind: 'turn', code: 'interrupted' })
  })

  it('returns null for a body that is not a conversation', () => {
    expect(readConversation(null)).toBeNull()
    expect(readConversation({ messages: [] })).toBeNull()
  })

  it('gives every rebuilt message a distinct id', () => {
    const ids = (readConversation(stored)?.messages ?? []).map((m) => m.id)
    expect(new Set(ids).size).toBe(ids.length)
  })
})
