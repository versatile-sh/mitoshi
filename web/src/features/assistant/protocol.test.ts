import { describe, expect, it } from 'vite-plus/test'
import { createSseParser, readEvent, type ChatEvent, type SseFrame } from './protocol'

const wire = [
  'event: start',
  'data: {"schema":"mitoshi.chat/1","conversation_id":"c1","turn_id":"t1","model":"m1"}',
  '',
  ': ping',
  '',
  'event: delta',
  'data: {"delta":"Hello "}',
  '',
  'event: delta',
  'data: {"delta":"wörld"}',
  '',
  'event: tool_call',
  'data: {"call_id":"k1","tool":"list_runs","input":{"repo":"o/r"}}',
  '',
  'event: tool_result',
  'data: {"call_id":"k1","tool":"list_runs","kind":"run_summary","ref":{"path":"/api/runs","query":{"repo":"o/r"}}}',
  '',
  'event: usage',
  'data: {"input":10,"output":4,"cache_read":2,"cost_micro_usd":1500}',
  '',
  'event: done',
  'data: {"stop_reason":"end_turn","conversation_id":"c1","usage":{"input":10,"output":4,"cache_read":2,"cost_micro_usd":1500}}',
  '',
  '',
].join('\n')

const parseAll = (chunks: string[]): SseFrame[] => {
  const parser = createSseParser()
  return chunks.flatMap((c) => parser.push(c))
}

const events = (frames: SseFrame[]): ChatEvent[] =>
  frames.flatMap((f) => {
    const e = readEvent(f)
    return e === null ? [] : [e]
  })

describe('createSseParser', () => {
  it('reads a whole stream in one chunk and skips the ping comment', () => {
    const frames = parseAll([wire])
    expect(frames.map((f) => f.event)).toEqual([
      'start',
      'delta',
      'delta',
      'tool_call',
      'tool_result',
      'usage',
      'done',
    ])
  })

  it('gives the same frames however the stream is split', () => {
    const whole = parseAll([wire])
    for (const size of [1, 2, 3, 7, 16, 64]) {
      const chunks: string[] = []
      for (let i = 0; i < wire.length; i += size) chunks.push(wire.slice(i, i + size))
      expect(parseAll(chunks)).toEqual(whole)
    }
  })

  it('treats CRLF and lone CR as line ends, also when a CRLF is split between chunks', () => {
    const frames = parseAll([
      'event: delta\r\ndata: {"delta":"a"}\r',
      '\n\r\nevent: delta\rdata: {"delta":"b"}\r\r',
      '\n',
    ])
    expect(events(frames)).toEqual([
      { type: 'delta', text: 'a' },
      { type: 'delta', text: 'b' },
    ])
  })

  it('joins several data lines with a newline and strips one leading space only', () => {
    const [frame] = parseAll(['event: x\ndata: a\ndata:  b\n\n'])
    expect(frame?.data).toBe('a\n b')
  })

  it('holds an unfinished frame until its blank line arrives', () => {
    const parser = createSseParser()
    expect(parser.push('event: delta\ndata: {"delta":"x"}\n')).toEqual([])
    expect(parser.push('\n')).toHaveLength(1)
  })

  it('names a frame without an event line message', () => {
    expect(parseAll(['data: {}\n\n'])[0]?.event).toBe('message')
  })

  it('keeps the id of a frame', () => {
    expect(parseAll(['id: 7\nevent: delta\ndata: {"delta":"x"}\n\n'])[0]?.id).toBe('7')
  })

  it('keeps a character that a stream decoder held back across a multi-byte split', () => {
    const bytes = new TextEncoder().encode('data: {"delta":"é"}\n\n')
    const decoder = new TextDecoder()
    const cut = bytes.indexOf(0xc3) + 1
    const first = decoder.decode(bytes.slice(0, cut), { stream: true })
    const second = decoder.decode(bytes.slice(cut), { stream: true })
    expect(parseAll([first, second]).map((f) => JSON.parse(f.data))).toEqual([{ delta: 'é' }])
  })
})

const read = (body: object) =>
  readEvent({ event: 'tool_result', data: JSON.stringify({ call_id: 'k', tool: 't', ...body }), id: null })

const readError = (code: string) => readEvent({ event: 'error', data: JSON.stringify({ code }), id: null })

describe('readEvent', () => {
  it('maps a recorded stream to chat events', () => {
    expect(events(parseAll([wire]))).toEqual([
      { type: 'start', conversationId: 'c1', turnId: 't1', model: 'm1' },
      { type: 'delta', text: 'Hello ' },
      { type: 'delta', text: 'wörld' },
      { type: 'tool_call', callId: 'k1', tool: 'list_runs', input: { repo: 'o/r' } },
      {
        type: 'tool_result',
        callId: 'k1',
        tool: 'list_runs',
        outcome: { status: 'ref', kind: 'run_summary', path: '/api/runs', query: { repo: 'o/r' } },
      },
      { type: 'usage', usage: { input: 10, output: 4, cacheRead: 2, costMicroUsd: 1500 } },
      {
        type: 'done',
        stop: 'end_turn',
        conversationId: 'c1',
        usage: { input: 10, output: 4, cacheRead: 2, costMicroUsd: 1500 },
      },
    ])
  })

  it('reads each tool result form', () => {
    expect(read({ data: { a: 1 } })).toMatchObject({
      outcome: { status: 'data', kind: null, data: { a: 1 } },
    })
    expect(read({ omitted: true, kind: 'fix_prompt' })).toMatchObject({
      outcome: { status: 'omitted', kind: 'fix_prompt' },
    })
    expect(read({ error: 'not_found' })).toMatchObject({ outcome: { status: 'error', code: 'not_found' } })
    expect(read({})).toMatchObject({ outcome: { status: 'omitted' } })
  })

  it('maps an error event to its code and an unknown code to internal', () => {
    expect(readError('budget_exceeded')).toEqual({ type: 'error', code: 'budget_exceeded' })
    expect(readError('something_new')).toEqual({ type: 'error', code: 'internal' })
  })

  it('drops frames of another type and frames that are not JSON', () => {
    expect(readEvent({ event: 'future', data: '{}', id: null })).toBeNull()
    expect(readEvent({ event: 'delta', data: 'not json', id: null })).toBeNull()
    expect(readEvent({ event: 'delta', data: '[1]', id: null })).toBeNull()
    expect(readEvent({ event: 'delta', data: '{"delta":3}', id: null })).toBeNull()
  })

  it('falls back to end_turn for an unknown stop reason', () => {
    expect(readEvent({ event: 'done', data: '{"stop_reason":"new"}', id: null })).toMatchObject({
      stop: 'end_turn',
    })
  })
})
