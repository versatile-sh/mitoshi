export type StepLabel = { text: string; full: string }

const PIN = /@([0-9a-f]{7})[0-9a-f]{33}\b/g
const MAX = 72

export const stepLabel = (name: string): StepLabel => {
  const full = name.trim()
  const first = (full.split('\n')[0] ?? '').replace(/\s+/g, ' ').trim()
  const post = /^Post Run\s+/.test(first)
  const stripped = first.replace(/^(Post )?Run\s+/, '').replace(PIN, '@$1')
  const base = stripped || first
  const text = `${post ? 'Post ' : ''}${base}`
  return { text: text.length > MAX ? `${text.slice(0, MAX - 1)}…` : text, full }
}
