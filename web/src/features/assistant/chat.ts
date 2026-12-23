import type { Problem } from '../../lib/problem'
import type { ChatContext, ChatEvent, StopReason, ToolOutcome, TurnErrorCode, Usage } from './protocol'

export type Failure =
  | { kind: 'turn'; code: TurnErrorCode }
  | { kind: 'http'; problem: Problem }
  | { kind: 'network' }

export type ToolStep = { callId: string; tool: string; input: unknown; outcome: ToolOutcome | null }

export type Block = { kind: 'text'; text: string } | { kind: 'tool'; step: ToolStep }

export type UserMessage = { id: string; role: 'user'; text: string }

export type AssistantState = 'streaming' | 'done' | 'stopped' | 'failed'

export type AssistantMessage = {
  id: string
  role: 'assistant'
  blocks: Block[]
  state: AssistantState
  stop: StopReason | null
  failure: Failure | null
  model: string
  usage: Usage | null
}

export type Message = UserMessage | AssistantMessage

export type Chat = {
  conversationId: string | null
  context: ChatContext | null
  /** What it is about in words, as the page named it when the conversation began. */
  about: string
  messages: Message[]
  busy: boolean
  serial: number
}

export type ChatAction =
  | { type: 'send'; text: string; context: ChatContext | null; about?: string }
  | { type: 'retry' }
  | { type: 'event'; event: ChatEvent }
  | { type: 'http-failed'; problem: Problem }
  | { type: 'network-failed' }
  | { type: 'ended' }
  | { type: 'stopped' }
  | { type: 'load'; chat: Chat }
  | { type: 'reset' }

export const emptyChat = (): Chat => ({
  conversationId: null,
  context: null,
  about: '',
  messages: [],
  busy: false,
  serial: 0,
})

const placeholder = (id: string): AssistantMessage => ({
  id,
  role: 'assistant',
  blocks: [],
  state: 'streaming',
  stop: null,
  failure: null,
  model: '',
  usage: null,
})

const editLast = (chat: Chat, edit: (m: AssistantMessage) => AssistantMessage): Chat => {
  const last = chat.messages.at(-1)
  if (last?.role !== 'assistant') return chat
  return { ...chat, messages: [...chat.messages.slice(0, -1), edit(last)] }
}

const finish = (chat: Chat, patch: Partial<AssistantMessage>): Chat => ({
  ...editLast(chat, (m) => ({ ...m, ...patch })),
  busy: false,
})

const appendText = (blocks: Block[], text: string): Block[] => {
  const last = blocks.at(-1)
  if (last?.kind === 'text') return [...blocks.slice(0, -1), { kind: 'text', text: last.text + text }]
  return [...blocks, { kind: 'text', text }]
}

const withResult = (blocks: Block[], callId: string, tool: string, outcome: ToolOutcome): Block[] => {
  const found = blocks.some((b) => b.kind === 'tool' && b.step.callId === callId)
  if (!found) return [...blocks, { kind: 'tool', step: { callId, tool, input: undefined, outcome } }]
  return blocks.map((b) =>
    b.kind === 'tool' && b.step.callId === callId ? { kind: 'tool', step: { ...b.step, outcome } } : b,
  )
}

const withCall = (blocks: Block[], callId: string, tool: string, input: unknown): Block[] =>
  blocks.some((b) => b.kind === 'tool' && b.step.callId === callId)
    ? blocks
    : [...blocks, { kind: 'tool', step: { callId, tool, input, outcome: null } }]

const apply = (chat: Chat, event: ChatEvent): Chat => {
  switch (event.type) {
    case 'start':
      return {
        ...editLast(chat, (m) => ({ ...m, model: event.model })),
        conversationId: event.conversationId === '' ? chat.conversationId : event.conversationId,
      }
    case 'delta':
      return editLast(chat, (m) => ({ ...m, blocks: appendText(m.blocks, event.text) }))
    case 'tool_call':
      return editLast(chat, (m) => ({
        ...m,
        blocks: withCall(m.blocks, event.callId, event.tool, event.input),
      }))
    case 'tool_result':
      return editLast(chat, (m) => ({
        ...m,
        blocks: withResult(m.blocks, event.callId, event.tool, event.outcome),
      }))
    case 'usage':
      return editLast(chat, (m) => ({ ...m, usage: event.usage }))
    case 'done':
      return {
        ...finish(chat, { state: 'done', stop: event.stop, usage: event.usage }),
        conversationId: event.conversationId === '' ? chat.conversationId : event.conversationId,
      }
    default:
      return finish(chat, { state: 'failed', failure: { kind: 'turn', code: event.code } })
  }
}

const send = (chat: Chat, text: string, context: ChatContext | null, about: string): Chat => {
  if (chat.busy) return chat
  const opens = chat.conversationId === null
  const user: UserMessage = { id: `m${chat.serial}`, role: 'user', text }
  return {
    ...chat,
    context: opens ? context : chat.context,
    about: opens ? about : chat.about,
    messages: [...chat.messages, user, placeholder(`m${chat.serial + 1}`)],
    busy: true,
    serial: chat.serial + 2,
  }
}

const retry = (chat: Chat): Chat => {
  const last = chat.messages.at(-1)
  const before = chat.messages.at(-2)
  if (chat.busy || last?.role !== 'assistant' || before?.role !== 'user' || last.state === 'done') return chat
  return {
    ...chat,
    messages: [...chat.messages.slice(0, -1), placeholder(`m${chat.serial}`)],
    busy: true,
    serial: chat.serial + 1,
  }
}

/** The next state of a conversation for one action; pure, so a recorded stream replays to the same thread. */
export const reduceChat = (chat: Chat, action: ChatAction): Chat => {
  switch (action.type) {
    case 'send':
      return send(chat, action.text, action.context, action.about ?? '')
    case 'retry':
      return retry(chat)
    case 'event':
      return chat.busy ? apply(chat, action.event) : chat
    case 'http-failed':
      return finish(chat, { state: 'failed', failure: { kind: 'http', problem: action.problem } })
    case 'network-failed':
      return finish(chat, { state: 'failed', failure: { kind: 'network' } })
    case 'ended':
      return chat.busy
        ? finish(chat, { state: 'failed', failure: { kind: 'turn', code: 'interrupted' } })
        : chat
    case 'stopped':
      return chat.busy ? finish(chat, { state: 'stopped' }) : chat
    case 'load':
      return action.chat
    default:
      return emptyChat()
  }
}

/** The text of the last question, which a retry sends again. */
export const lastQuestion = (chat: Chat): string | null => {
  const user = chat.messages.findLast((m) => m.role === 'user')
  return user?.role === 'user' ? user.text : null
}

/** True when an answer can be asked for again: it failed or was stopped, and what it lacked is not a policy refusal. */
export const canRetry = (failure: Failure | null, state: AssistantState): boolean => {
  if (state === 'stopped') return true
  if (failure === null) return false
  if (failure.kind === 'network') return true
  if (failure.kind === 'turn')
    return (
      failure.code === 'interrupted' ||
      failure.code === 'timeout' ||
      failure.code === 'provider_unavailable' ||
      failure.code === 'internal'
    )
  return failure.problem.status === 429 || failure.problem.status >= 500
}
