import { createExternalStore, useExternalStore } from '../../lib/externalStore'
import { emptyChat, lastQuestion, reduceChat, type Chat, type ChatAction } from './chat'
import { streamChat } from './client'
import type { ChatContext, ChatEvent, ChatRequest } from './protocol'

const store = createExternalStore<Chat>(emptyChat())

let turn: AbortController | null = null

const dispatch = (action: ChatAction): void => store.update((chat) => reduceChat(chat, action))

const run = async (request: ChatRequest): Promise<void> => {
  const controller = new AbortController()
  turn = controller
  let terminal = false
  const end = await streamChat(request, controller.signal, (event: ChatEvent) => {
    if (event.type === 'done' || event.type === 'error') terminal = true
    dispatch({ type: 'event', event })
  })
  if (turn !== controller) return
  turn = null
  if (end.kind === 'http') dispatch({ type: 'http-failed', problem: end.problem })
  else if (end.kind === 'network') dispatch({ type: 'network-failed' })
  else if (end.kind === 'aborted') dispatch({ type: 'stopped' })
  else if (!terminal) dispatch({ type: 'ended' })
}

const requestOf = (chat: Chat, message: string, context: ChatContext | null): ChatRequest =>
  chat.conversationId !== null
    ? { message, conversation_id: chat.conversationId }
    : { message, ...(context === null ? {} : { context }) }

export const useChat = (): Chat => useExternalStore(store)

/** Sends a question; the context opens a conversation and is ignored once one exists. */
export const sendQuestion = (message: string, context: ChatContext | null, about = ''): void => {
  const before = store.get()
  if (before.busy) return
  dispatch({ type: 'send', text: message, context, about })
  void run(requestOf(before, message, context))
}

/** Asks the last question again in the same conversation, after an answer failed or was stopped. */
export const retryQuestion = (): void => {
  const before = store.get()
  const question = lastQuestion(before)
  if (before.busy || question === null) return
  dispatch({ type: 'retry' })
  if (store.get().busy) void run(requestOf(before, question, before.context))
}

/** Aborts the fetch, which cancels the turn on the server. */
export const stopTurn = (): void => {
  turn?.abort()
}

/** Drops the open conversation and starts a blank one; a turn in flight is stopped first. */
export const newConversation = (): void => {
  turn?.abort()
  turn = null
  dispatch({ type: 'reset' })
}

export const loadConversation = (chat: Chat): void => {
  turn?.abort()
  turn = null
  dispatch({ type: 'load', chat })
}

export const currentChat = (): Chat => store.get()
