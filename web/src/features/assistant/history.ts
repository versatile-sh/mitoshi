import { isPlainRecord } from '../../lib/record'
import { emptyChat, type AssistantMessage, type Block, type Chat, type Message } from './chat'
import { subjectOf } from './context'
import { stopReasons, type ChatContext } from './protocol'

export type ConversationSummary = {
  id: string
  title: string
  context: ChatContext | null
  updatedAt: string
}

const num = (v: unknown): number | undefined =>
  typeof v === 'number' && Number.isFinite(v) && v > 0 ? v : undefined

export const readContext = (v: unknown): ChatContext | null => {
  if (!isPlainRecord(v) || typeof v['repo'] !== 'string' || v['repo'] === '') return null
  const run = num(v['run_id'])
  const attempt = num(v['attempt'])
  const job = num(v['job'])
  const pr = num(v['pr'])
  return {
    repo: v['repo'],
    ...(run === undefined ? {} : { run_id: run }),
    ...(attempt === undefined ? {} : { attempt }),
    ...(job === undefined ? {} : { job }),
    ...(pr === undefined ? {} : { pr }),
  }
}

/** Where a past conversation began, in words; empty when it began with nothing. */
export const whereOf = (ctx: ChatContext | null): string => {
  if (ctx === null) return ''
  if (ctx.run_id !== undefined) return `A run of ${ctx.repo}`
  return ctx.pr === undefined ? ctx.repo : `Pull request #${ctx.pr} of ${ctx.repo}`
}

/** Keeps the well-formed rows of `GET /api/assistant/conversations`, newest first as the server sent them. */
export const readConversationList = (body: unknown): ConversationSummary[] => {
  const rows = isPlainRecord(body) && Array.isArray(body['conversations']) ? body['conversations'] : []
  return rows.flatMap((r): ConversationSummary[] =>
    isPlainRecord(r) && typeof r['id'] === 'string' && r['id'] !== ''
      ? [
          {
            id: r['id'],
            title: typeof r['title'] === 'string' ? r['title'] : '',
            context: readContext(r['context']),
            updatedAt: typeof r['updated_at'] === 'string' ? r['updated_at'] : '',
          },
        ]
      : [],
  )
}

const blank = (id: string): AssistantMessage => ({
  id,
  role: 'assistant',
  blocks: [],
  state: 'done',
  stop: null,
  failure: null,
  model: '',
  usage: null,
})

const joinText = (blocks: Block[], text: string): Block[] => {
  const last = blocks.at(-1)
  return last?.kind === 'text'
    ? [...blocks.slice(0, -1), { kind: 'text', text: `${last.text}\n\n${text}` }]
    : [...blocks, { kind: 'text', text }]
}

const settle = (m: AssistantMessage, reason: string): AssistantMessage => {
  if (reason === 'interrupted')
    return { ...m, state: 'failed', failure: { kind: 'turn', code: 'interrupted' } }
  if (reason === 'error') return { ...m, state: 'failed', failure: { kind: 'turn', code: 'internal' } }
  const stop = stopReasons.find((s) => s === reason) ?? null
  return { ...m, state: 'done', stop, failure: null }
}

const withOutcome = (blocks: Block[], callId: string, isError: boolean): Block[] =>
  blocks.map((b) =>
    b.kind === 'tool' && b.step.callId === callId
      ? {
          kind: 'tool',
          step: {
            ...b.step,
            outcome: isError
              ? { status: 'error', kind: null, code: 'tool_error' }
              : { status: 'unavailable' },
          },
        }
      : b,
  )

const readParts = (v: unknown): Record<string, unknown>[] => (Array.isArray(v) ? v.filter(isPlainRecord) : [])

const ordered = (v: unknown): Record<string, unknown>[] =>
  (Array.isArray(v) ? v.filter(isPlainRecord) : []).toSorted(
    (a, b) => (num(a['seq']) ?? 0) - (num(b['seq']) ?? 0),
  )

/** Rebuilds a thread from a stored conversation: the stored parts keep the questions, the text and each tool's input, never its result. */
export const readConversation = (body: unknown): Chat | null => {
  if (!isPlainRecord(body) || typeof body['id'] !== 'string' || body['id'] === '') return null
  const messages: Message[] = []
  let serial = 0
  const next = (): string => `m${serial++}`
  const lastAssistant = (): AssistantMessage | null => {
    const m = messages.at(-1)
    return m?.role === 'assistant' ? m : null
  }
  const setLast = (m: AssistantMessage): void => {
    messages[messages.length - 1] = m
  }
  for (const m of ordered(body['messages'])) {
    const parts = readParts(m['parts'])
    if (m['role'] === 'user') {
      const text = parts
        .flatMap((p) => (p['type'] === 'text' && typeof p['text'] === 'string' ? [p['text']] : []))
        .join('\n')
      if (text !== '') messages.push({ id: next(), role: 'user', text })
      for (const p of parts) {
        const cur = lastAssistant()
        if (p['type'] === 'tool_result' && typeof p['call_id'] === 'string' && cur)
          setLast({ ...cur, blocks: withOutcome(cur.blocks, p['call_id'], p['is_error'] === true) })
      }
      continue
    }
    if (m['role'] !== 'assistant') continue
    let cur = lastAssistant() ?? blank(next())
    if (lastAssistant() === null) messages.push(cur)
    if (typeof m['model'] === 'string' && m['model'] !== '') cur = { ...cur, model: m['model'] }
    for (const p of parts) {
      if (p['type'] === 'text' && typeof p['text'] === 'string' && p['text'] !== '')
        cur = { ...cur, blocks: joinText(cur.blocks, p['text']) }
      else if (p['type'] === 'tool_call' && typeof p['call_id'] === 'string')
        cur = {
          ...cur,
          blocks: [
            ...cur.blocks,
            {
              kind: 'tool',
              step: {
                callId: p['call_id'],
                tool: typeof p['tool'] === 'string' ? p['tool'] : '',
                input: p['input'],
                outcome: null,
              },
            },
          ],
        }
      else if (p['type'] === 'stop' && typeof p['text'] === 'string') cur = settle(cur, p['text'])
    }
    setLast(cur)
  }
  const context = readContext(body['context'])
  return {
    ...emptyChat(),
    conversationId: body['id'],
    context,
    about: subjectOf(context),
    messages,
    serial,
  }
}
