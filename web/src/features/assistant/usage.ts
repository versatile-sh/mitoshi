import { plural } from '../../lib/format'
import type { Usage } from './protocol'

const compact = new Intl.NumberFormat('en', { notation: 'compact', maximumFractionDigits: 1 })

/** Micro-dollars as dollars: four decimals under a cent, two above, so a cheap turn never reads as zero. */
export const costLabel = (micro: number): string => {
  const usd = micro / 1_000_000
  if (usd === 0) return '$0.00'
  return usd < 0.01 ? `$${usd.toFixed(4)}` : `$${usd.toFixed(2)}`
}

/** Who gave an answer and what it cost; empty when neither is known. */
export const answeredBy = (model: string, usage: Usage | null): string => {
  const cost = usage === null ? '' : costLabel(usage.costMicroUsd)
  if (model === '') return cost === '' ? '' : `This answer cost ${cost}`
  return cost === '' ? `Answered by ${model}` : `Answered by ${model} for ${cost}`
}

/** What the model read and wrote for one answer. */
export const tokensLine = (usage: Usage): string => {
  const cached = usage.cacheRead > 0 ? ` and ${compact.format(usage.cacheRead)} from the cache` : ''
  return `Tokens: ${compact.format(usage.input)} read${cached}, ${compact.format(usage.output)} written`
}

const encoder = new TextEncoder()

export const MAX_MESSAGE_BYTES = 8000

/** The size the server limits: bytes of the trimmed message, not characters. */
export const messageBytes = (text: string): number => encoder.encode(text.trim()).length

/** How much of a question is over the limit, in words; empty when it fits. */
export const tooLong = (text: string): string => {
  const over = messageBytes(text) - MAX_MESSAGE_BYTES
  return over > 0 ? `This question is too long. Shorten it by about ${plural(over, 'character')}.` : ''
}
