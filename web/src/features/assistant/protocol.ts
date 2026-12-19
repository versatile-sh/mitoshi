import { isPlainRecord } from '../../lib/record'

export const CHAT_SCHEMA = 'mitoshi.chat/1'

export const turnErrorCodes = [
  'budget_exceeded',
  'provider_unavailable',
  'interrupted',
  'timeout',
  'policy',
  'internal',
] as const
export type TurnErrorCode = (typeof turnErrorCodes)[number]

export const toolErrorCodes = ['not_found', 'invalid_input', 'tool_error', 'limit'] as const
export type ToolErrorCode = (typeof toolErrorCodes)[number]

export const stopReasons = ['end_turn', 'max_tokens', 'refusal', 'tool_limit'] as const
export type StopReason = (typeof stopReasons)[number]

export type Usage = { input: number; output: number; cacheRead: number; costMicroUsd: number }

export type ChatContext = { repo: string; run_id?: number; attempt?: number; job?: number; pr?: number }

export type ChatRequest = { message: string; conversation_id?: string; context?: ChatContext }

export type ToolOutcome =
  | { status: 'data'; kind: string | null; data: unknown }
  | { status: 'ref'; kind: string | null; path: string; query: Record<string, string> }
  | { status: 'omitted'; kind: string | null }
  | { status: 'error'; kind: string | null; code: string }
  | { status: 'unavailable' }

export type ChatEvent =
  | { type: 'start'; conversationId: string; turnId: string; model: string }
  | { type: 'delta'; text: string }
  | { type: 'tool_call'; callId: string; tool: string; input: unknown }
  | { type: 'tool_result'; callId: string; tool: string; outcome: ToolOutcome }
  | { type: 'usage'; usage: Usage }
  | { type: 'done'; stop: StopReason; conversationId: string; usage: Usage }
  | { type: 'error'; code: TurnErrorCode }

export type SseFrame = { event: string; data: string; id: string | null }

export type SseParser = { push: (text: string) => SseFrame[] }

const LINE_END = /\r\n|\r|\n/g

/** An incremental server-sent events parser: feed it decoded text in any split and it returns the frames completed so far. */
export const createSseParser = (): SseParser => {
  let buffer = ''
  let event = ''
  let data: string[] = []
  let id: string | null = null
  const field = (line: string): void => {
    const at = line.indexOf(':')
    const name = at === -1 ? line : line.slice(0, at)
    const raw = at === -1 ? '' : line.slice(at + 1)
    const value = raw.startsWith(' ') ? raw.slice(1) : raw
    if (name === 'event') event = value
    else if (name === 'data') data.push(value)
    else if (name === 'id') id = value
  }
  return {
    push: (text) => {
      buffer += text
      const frames: SseFrame[] = []
      let start = 0
      LINE_END.lastIndex = 0
      for (;;) {
        const m = LINE_END.exec(buffer)
        if (m === null) break
        if (m[0] === '\r' && m.index + 1 === buffer.length) break
        const line = buffer.slice(start, m.index)
        start = m.index + m[0].length
        if (line === '') {
          if (data.length > 0 || event !== '')
            frames.push({ event: event || 'message', data: data.join('\n'), id })
          event = ''
          data = []
          id = null
        } else if (!line.startsWith(':')) field(line)
      }
      buffer = buffer.slice(start)
      return frames
    },
  }
}

const isNumber = (v: unknown): v is number => typeof v === 'number' && Number.isFinite(v)

const text = (v: unknown): string => (typeof v === 'string' ? v : '')

const oneOf = <T extends string>(list: readonly T[], v: unknown): T | null =>
  list.find((x) => x === v) ?? null

const readUsage = (v: unknown): Usage => {
  const u = isPlainRecord(v) ? v : {}
  const n = (k: string): number => (isNumber(u[k]) ? u[k] : 0)
  return {
    input: n('input'),
    output: n('output'),
    cacheRead: n('cache_read'),
    costMicroUsd: n('cost_micro_usd'),
  }
}

const readQuery = (v: unknown): Record<string, string> =>
  isPlainRecord(v)
    ? Object.fromEntries(Object.entries(v).filter((e): e is [string, string] => typeof e[1] === 'string'))
    : {}

const readOutcome = (b: Record<string, unknown>): ToolOutcome => {
  const kind = typeof b['kind'] === 'string' && b['kind'] !== '' ? b['kind'] : null
  if (typeof b['error'] === 'string' && b['error'] !== '') return { status: 'error', kind, code: b['error'] }
  if (b['omitted'] === true) return { status: 'omitted', kind }
  const ref = b['ref']
  if (isPlainRecord(ref) && typeof ref['path'] === 'string')
    return { status: 'ref', kind, path: ref['path'], query: readQuery(ref['query']) }
  if (b['data'] !== undefined) return { status: 'data', kind, data: b['data'] }
  return { status: 'omitted', kind }
}

/** Reads one frame into a chat event; a frame of another type, or one that is not valid JSON, is dropped. */
export const readEvent = (frame: SseFrame): ChatEvent | null => {
  let body: unknown
  try {
    body = JSON.parse(frame.data)
  } catch {
    return null
  }
  if (!isPlainRecord(body)) return null
  switch (frame.event) {
    case 'start':
      return {
        type: 'start',
        conversationId: text(body['conversation_id']),
        turnId: text(body['turn_id']),
        model: text(body['model']),
      }
    case 'delta':
      return typeof body['delta'] === 'string' ? { type: 'delta', text: body['delta'] } : null
    case 'tool_call':
      return typeof body['call_id'] === 'string'
        ? { type: 'tool_call', callId: body['call_id'], tool: text(body['tool']), input: body['input'] }
        : null
    case 'tool_result':
      return typeof body['call_id'] === 'string'
        ? {
            type: 'tool_result',
            callId: body['call_id'],
            tool: text(body['tool']),
            outcome: readOutcome(body),
          }
        : null
    case 'usage':
      return { type: 'usage', usage: readUsage(body) }
    case 'done':
      return {
        type: 'done',
        stop: oneOf(stopReasons, body['stop_reason']) ?? 'end_turn',
        conversationId: text(body['conversation_id']),
        usage: readUsage(body['usage']),
      }
    case 'error':
      return { type: 'error', code: oneOf(turnErrorCodes, body['code']) ?? 'internal' }
    default:
      return null
  }
}
