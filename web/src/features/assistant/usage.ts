import type { Usage } from './protocol'

const compact = new Intl.NumberFormat('en', { notation: 'compact', maximumFractionDigits: 1 })

/** Micro-dollars as dollars: four decimals under a cent, two above, so a cheap turn never reads as zero. */
export const costLabel = (micro: number): string => {
  const usd = micro / 1_000_000
  if (usd === 0) return '$0.00'
  return usd < 0.01 ? `$${usd.toFixed(4)}` : `$${usd.toFixed(2)}`
}

/** One line for the footer of the panel: the model, the tokens in and out, and the cost of the turn. */
export const usageLine = (model: string, usage: Usage | null): string => {
  const parts: string[] = []
  if (model !== '') parts.push(model)
  if (usage !== null) {
    parts.push(`${compact.format(usage.input)} in`, `${compact.format(usage.output)} out`)
    if (usage.cacheRead > 0) parts.push(`${compact.format(usage.cacheRead)} cached`)
    parts.push(costLabel(usage.costMicroUsd))
  }
  return parts.join(' · ')
}

const encoder = new TextEncoder()

export const MAX_MESSAGE_BYTES = 8000

/** The size the server limits: bytes of the trimmed message, not characters. */
export const messageBytes = (text: string): number => encoder.encode(text.trim()).length
