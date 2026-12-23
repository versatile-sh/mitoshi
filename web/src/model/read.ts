import { isPlainRecord } from '../lib/record'
import type { Freshness } from './types'

export type Json = Record<string, unknown>

export type StepLabel = { text: string; full: string }

const PIN = /@([0-9a-f]{7})[0-9a-f]{33}\b/g
const MAX = 72

export const asRecord = (v: unknown): Json => (isPlainRecord(v) ? v : {})

export const str = (v: unknown): string => (typeof v === 'string' ? v : '')

/** A finite number, or `fallback` (0 by default) for anything else. */
export const num = (v: unknown, fallback = 0): number =>
  typeof v === 'number' && Number.isFinite(v) ? v : fallback

export const numOrNull = (v: unknown): number | null =>
  typeof v === 'number' && Number.isFinite(v) ? v : null

export const list = (v: unknown): Json[] => (Array.isArray(v) ? v.filter(isPlainRecord) : [])

export const texts = (v: unknown): string[] =>
  Array.isArray(v) ? v.filter((x): x is string => typeof x === 'string') : []

/** The age of an answer and the checks behind it, each only where the server sent it. */
export const freshness = (v: Json): Freshness => ({
  ...(typeof v['at'] === 'string' ? { at: v['at'] } : {}),
  ...(typeof v['reading'] === 'number' ? { reading: v['reading'] } : {}),
})

export const pad = (n: number): string => String(n).padStart(2, '0')

/** An ISO timestamp as `YYYY-MM-DD HH:MM:SS`. */
export const stamp = (iso: string): string => iso.slice(0, 19).replace('T', ' ')

/** Short display name of a step: no `Run` prefix, pinned actions cut to seven characters, one line. */
export const stepLabel = (name: string): StepLabel => {
  const full = name.trim()
  const first = (full.split('\n')[0] ?? '').replace(/\s+/g, ' ').trim()
  const post = /^Post Run\s+/.test(first)
  const stripped = first.replace(/^(Post )?Run\s+/, '').replace(PIN, '@$1')
  const base = stripped || first
  const text = `${post ? 'Post ' : ''}${base}`
  return { text: text.length > MAX ? `${text.slice(0, MAX - 1)}…` : text, full }
}
