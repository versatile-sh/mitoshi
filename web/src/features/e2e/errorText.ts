import { parseAnsi } from '../../lib/ansi'
import type { E2EError } from './types'

export type ErrorParts = { message: string; stack: string; place: string }

const CALL = /^\s+at\s/
const OWN_CALL = /webpack:\/\/[^/]*\/(?:\.\/)?([^\s()?]+):(\d+):\d+/

/** Terminal text without its colour codes. */
export const plain = (text: string): string =>
  parseAnsi(text)
    .map((r) => r.text)
    .join('')

const joined = (lines: readonly string[]): string =>
  lines
    .join('\n')
    .replace(/^(?:[ \t]*\n)+/, '')
    .trimEnd()

const ownPlace = (stack: string): string => {
  const calls = stack.split('\n').map((l) => OWN_CALL.exec(plain(l)))
  const own = calls.find((m) => m?.[1] !== undefined && !m[1].includes('node_modules'))
  return own ? `${own[1]}:${own[2]}` : ''
}

/** What an error says, the calls under it and where it was thrown, each once: Cypress writes the calls at the end of the message, and Playwright repeats the message on top of the stack. */
export const errorParts = (e: E2EError): ErrorParts => {
  const said = e.message.split('\n')
  const calls = said.findLastIndex((l) => l.trim() !== '' && !CALL.test(plain(l))) + 1
  const below = e.stack.split('\n')
  const own = below.findIndex((l, i) => l !== said[i])
  const stack = [joined(said.slice(calls)), own === -1 ? '' : joined(below.slice(own))]
    .filter(Boolean)
    .join('\n')
  return {
    message: joined(said.slice(0, calls)),
    stack,
    place: e.file ? `${e.file}${e.line ? `:${e.line}` : ''}` : ownPlace(stack),
  }
}
