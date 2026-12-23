import { describe, expect, it } from 'vite-plus/test'
import { fromStatus } from '../../lib/problem'
import {
  canRetry,
  emptyChat,
  lastQuestion,
  reduceChat,
  type AssistantMessage,
  type Chat,
  type ChatAction,
} from './chat'
import type { ChatEvent } from './protocol'

const usage = { input: 1, output: 2, cacheRead: 0, costMicroUsd: 10 }

const run = (actions: ChatAction[], from: Chat = emptyChat()): Chat => actions.reduce(reduceChat, from)

const ev = (event: ChatEvent): ChatAction => ({ type: 'event', event })

const ask = {
  type: 'send',
  text: 'why slow?',
  context: { repo: 'o/r', run_id: 5, attempt: 1 },
} satisfies ChatAction

const answer = (chat: Chat): AssistantMessage => {
  const last = chat.messages.at(-1)
  if (last?.role !== 'assistant') throw new Error('no answer')
  return last
}

const streamed: ChatAction[] = [
  ask,
  ev({ type: 'start', conversationId: 'c1', turnId: 't1', model: 'm1' }),
  ev({ type: 'delta', text: 'The ' }),
  ev({ type: 'delta', text: 'cache missed.' }),
  ev({ type: 'tool_call', callId: 'k1', tool: 'get_run', input: { url: 'u' } }),
  ev({
    type: 'tool_result',
    callId: 'k1',
    tool: 'get_run',
    outcome: { status: 'data', kind: null, data: { a: 1 } },
  }),
  ev({ type: 'delta', text: ' Done.' }),
  ev({ type: 'usage', usage }),
  ev({ type: 'done', stop: 'end_turn', conversationId: 'c1', usage }),
]

describe('reduceChat', () => {
  it('replays a recorded stream into one finished answer with ordered blocks', () => {
    const chat = run(streamed)
    expect(chat.busy).toBe(false)
    expect(chat.conversationId).toBe('c1')
    expect(chat.context).toEqual({ repo: 'o/r', run_id: 5, attempt: 1 })
    expect(chat.messages.map((m) => m.role)).toEqual(['user', 'assistant'])
    const a = answer(chat)
    expect(a.state).toBe('done')
    expect(a.model).toBe('m1')
    expect(a.usage).toEqual(usage)
    expect(a.blocks.map((b) => b.kind)).toEqual(['text', 'tool', 'text'])
    expect(a.blocks[0]).toEqual({ kind: 'text', text: 'The cache missed.' })
  })

  it('binds a tool result to its call by call id', () => {
    const a = answer(run(streamed))
    const tool = a.blocks.find((b) => b.kind === 'tool')
    expect(tool?.kind === 'tool' && tool.step.outcome).toEqual({ status: 'data', kind: null, data: { a: 1 } })
  })

  it('does not duplicate a call that is announced twice', () => {
    const chat = run([
      ask,
      ev({ type: 'tool_call', callId: 'k1', tool: 'get_run', input: {} }),
      ev({ type: 'tool_call', callId: 'k1', tool: 'get_run', input: {} }),
    ])
    expect(answer(chat).blocks).toHaveLength(1)
  })

  it('marks the answer failed on an error event and keeps what streamed before it', () => {
    const chat = run([ask, ev({ type: 'delta', text: 'half' }), ev({ type: 'error', code: 'timeout' })])
    const a = answer(chat)
    expect(a.state).toBe('failed')
    expect(a.failure).toEqual({ kind: 'turn', code: 'timeout' })
    expect(a.blocks).toEqual([{ kind: 'text', text: 'half' }])
    expect(chat.busy).toBe(false)
  })

  it('treats a close without a final event as an interruption', () => {
    const a = answer(run([ask, ev({ type: 'delta', text: 'x' }), { type: 'ended' }]))
    expect(a.failure).toEqual({ kind: 'turn', code: 'interrupted' })
  })

  it('records an HTTP refusal and a network failure on the pending answer', () => {
    const http = answer(run([ask, { type: 'http-failed', problem: fromStatus(429) }]))
    expect(http.failure).toMatchObject({ kind: 'http', problem: { status: 429 } })
    expect(answer(run([ask, { type: 'network-failed' }])).failure).toEqual({ kind: 'network' })
  })

  it('stops an answer and keeps its partial text', () => {
    const a = answer(run([ask, ev({ type: 'delta', text: 'part' }), { type: 'stopped' }]))
    expect(a.state).toBe('stopped')
    expect(a.blocks).toEqual([{ kind: 'text', text: 'part' }])
  })

  it('ignores events that arrive after the turn ended', () => {
    const done = run(streamed)
    expect(run([ev({ type: 'delta', text: 'late' }), { type: 'stopped' }, { type: 'ended' }], done)).toEqual(
      done,
    )
  })

  it('refuses a second question while one is streaming', () => {
    const busy = run([ask])
    expect(run([{ type: 'send', text: 'again', context: null }], busy)).toEqual(busy)
  })

  it('keeps the context of the first message, and its words, once a conversation exists', () => {
    const first = run([{ ...ask, about: 'the run “Fix the cache key” of o/r' }, ...streamed.slice(1)])
    const second = run([{ type: 'send', text: 'and?', context: { repo: 'x/y' }, about: 'x/y' }], first)
    expect(second.context).toEqual({ repo: 'o/r', run_id: 5, attempt: 1 })
    expect(second.about).toBe('the run “Fix the cache key” of o/r')
  })

  it('retries a failed answer by replacing it, not by adding a message', () => {
    const failed = run([ask, ev({ type: 'error', code: 'interrupted' })])
    const again = run([{ type: 'retry' }], failed)
    expect(again.busy).toBe(true)
    expect(again.messages).toHaveLength(2)
    expect(answer(again).state).toBe('streaming')
    expect(answer(again).blocks).toEqual([])
  })

  it('does not retry a finished answer', () => {
    const done = run(streamed)
    expect(run([{ type: 'retry' }], done)).toEqual(done)
  })

  it('loads a stored conversation and resets to a blank one', () => {
    const done = run(streamed)
    expect(run([{ type: 'load', chat: done }])).toEqual(done)
    expect(run([{ type: 'reset' }], done)).toEqual(emptyChat())
  })

  it('gives every message a distinct id', () => {
    const chat = run([...streamed, { type: 'send', text: 'again', context: null }])
    const ids = chat.messages.map((m) => m.id)
    expect(new Set(ids).size).toBe(ids.length)
  })
})

describe('lastQuestion and canRetry', () => {
  it('returns the text of the last user message', () => {
    expect(lastQuestion(emptyChat())).toBeNull()
    expect(lastQuestion(run(streamed))).toBe('why slow?')
  })

  it('offers a retry for a stopped, interrupted, timed-out or unreachable answer only', () => {
    expect(canRetry(null, 'stopped')).toBe(true)
    expect(canRetry({ kind: 'network' }, 'failed')).toBe(true)
    expect(canRetry({ kind: 'turn', code: 'interrupted' }, 'failed')).toBe(true)
    expect(canRetry({ kind: 'turn', code: 'timeout' }, 'failed')).toBe(true)
    expect(canRetry({ kind: 'turn', code: 'budget_exceeded' }, 'failed')).toBe(false)
    expect(canRetry({ kind: 'turn', code: 'policy' }, 'failed')).toBe(false)
    expect(canRetry(null, 'done')).toBe(false)
  })
})
