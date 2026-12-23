import type { ReactNode } from 'react'
import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vite-plus/test'
import { emptyChat, reduceChat, type Chat, type ChatAction } from './chat'
import { Composer } from './Composer'
import { ContextBar, type ContextBarProps } from './ContextBar'
import type { ChatEvent } from './protocol'
import { Thread } from './Thread'

const nothing = (): void => undefined

const html = (node: ReactNode): string => renderToStaticMarkup(node)

const words = (node: ReactNode): string =>
  html(node)
    .replaceAll(/<[^>]*>/g, ' ')
    .replaceAll(/\s+/g, ' ')

const count = (text: string, part: string | RegExp): number => text.split(part).length - 1

const usage = { input: 1200, output: 40, cacheRead: 0, costMicroUsd: 41_000 }

const chatOf = (...events: ChatEvent[]): Chat => {
  const ask: ChatAction = { type: 'send', text: 'Why slow?', context: { repo: 'o/r' }, about: 'o/r' }
  return events
    .map((event): ChatAction => ({ type: 'event', event }))
    .reduce(reduceChat, reduceChat(emptyChat(), ask))
}

const start: ChatEvent = { type: 'start', conversationId: 'c1', turnId: 't1', model: 'm1' }
const call = (callId: string): ChatEvent => ({ type: 'tool_call', callId, tool: 'get_run', input: {} })
const text: ChatEvent = { type: 'delta', text: 'The cache missed.' }
const done: ChatEvent = { type: 'done', stop: 'end_turn', conversationId: 'c1', usage }

const thread = (chat: Chat, starters: string[] = []) => (
  <Thread chat={chat} starters={starters} onAsk={nothing} />
)

const composer = (chat: Chat, draft = '', blocked = false) => (
  <Composer chat={chat} blocked={blocked} draft={draft} onDraft={nothing} onAsk={nothing} />
)

const bar = (props: Partial<ContextBarProps>) => (
  <ContextBar
    about=""
    chips={[]}
    repos={['o/r', 'x/y']}
    canRestore={false}
    onPick={nothing}
    onRemove={nothing}
    onRestore={nothing}
    {...props}
  />
)

const result: ChatEvent = {
  type: 'tool_result',
  callId: 'a',
  tool: 'get_run',
  outcome: { status: 'omitted', kind: null },
}

const working = (...events: ChatEvent[]): boolean =>
  words(thread(chatOf(...events))).includes('Working on it')

describe('the assistant panel before the first question', () => {
  it('says once that it changes nothing, and once where the question goes', () => {
    const all = words(
      <>
        {thread(emptyChat(), ['Why is this run slow?'])}
        {composer(emptyChat())}
      </>,
    )
    expect(count(all, 'never changes anything')).toBe(1)
    expect(count(all, 'model provider')).toBe(1)
  })

  it('offers its questions without a picture in front of each', () => {
    const out = html(thread(emptyChat(), ['Why is this run slow?', 'What failed?']))
    expect(count(out, 'class="as-starter"')).toBe(2)
    expect(out).not.toContain('<svg')
  })

  describe('on a page without a repository', () => {
    it('gives the choice that the question box asks for', () => {
      expect(html(composer(emptyChat(), '', true))).toContain('Choose a repository first')
      expect(html(bar({}))).toMatch(/<button[^>]*>.*Choose a repository/)
    })
  })

  describe('when a part was left out', () => {
    it('offers to take it back on the same line', () => {
      const chips = [{ id: 'repo' as const, label: 'o/r' }]
      expect(words(bar({ chips, canRestore: true }))).toMatch(/About o\/r .*Undo/)
      expect(words(bar({ chips }))).not.toContain('Undo')
    })
  })
})

describe('an answer', () => {
  it('puts the steps that follow each other into one list', () => {
    const out = html(thread(chatOf(start, call('a'), call('b'), text, call('c'), done)))
    expect(count(out, 'class="as-steps"')).toBe(2)
    expect(count(out, 'class="as-step"')).toBe(3)
  })

  it('says under its text who answered and what it cost, with the tokens on demand', () => {
    const out = html(thread(chatOf(start, text, done)))
    expect(out).toContain('Answered by m1 for $0.04')
    expect(out).toContain('aria-description="Tokens: 1.2K read, 40 written"')
  })

  it('says that it works while nothing on the screen moves', () => {
    expect(working(start)).toBe(true)
    expect(working(start, call('a'))).toBe(false)
    expect(working(start, call('a'), result)).toBe(true)
    expect(working(start, call('a'), result, text)).toBe(false)
    expect(working(start, text, done)).toBe(false)
  })

  it('keeps the way to ask again inside the box that says what failed', () => {
    const out = html(thread(chatOf(start, { type: 'error', code: 'provider_unavailable' })))
    const box = out.slice(out.indexOf('role="alert"'))
    expect(box).toMatch(/did not answer.*Ask again/s)
    expect(count(out, 'Ask again')).toBe(1)
  })
})

describe('the question box', () => {
  it('says how much has to go when the question is too long, and cannot be sent', () => {
    const out = html(composer(emptyChat(), 'a'.repeat(8100)))
    expect(out).toContain('Shorten it by about 100 characters')
    expect(out).toMatch(/type="submit"[^>]*disabled/)
  })
})

describe('what a conversation is about', () => {
  it('stays as one line once it began, with the reason why it cannot be changed', () => {
    const out = html(bar({ about: 'the run “Fix the cache key” of o/r' }))
    expect(out).toContain('About the run “Fix the cache key” of o/r')
    expect(out).toContain('aria-description="A conversation stays with what it began with.')
    expect(out).not.toContain('<button')
  })
})
