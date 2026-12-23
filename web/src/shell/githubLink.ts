import { href, type Route } from '../app/route'
import { isOurGitHub } from '../lib/githubWeb'

const SEGMENT = /^[\w.-]+$/
const DIGITS = /^\d{1,15}$/

const positive = (v: string | undefined): number | null => {
  if (v === undefined || !DIGITS.test(v)) return null
  const n = Number(v)
  return Number.isSafeInteger(n) && n > 0 ? n : null
}

/** The Mitoshi route a pasted link of GitHub points at, or null when the text is not a link to a repository there. */
export const githubRoute = (text: string): Route | null => {
  const raw = text.trim()
  if (raw === '' || /\s/.test(raw)) return null
  const bare = raw.replace(/^https?:\/\//i, '').replace(/[?#].*$/, '')
  const parts = bare.split('/').filter(Boolean)
  const host = (parts[0] ?? '').toLowerCase()
  if (!isOurGitHub(host)) return null
  const owner = parts[1]
  const name = parts[2]?.replace(/\.git$/i, '')
  if (!owner || !name || !SEGMENT.test(owner) || !SEGMENT.test(name)) return null
  const repo = `${owner}/${name}`
  const rest = parts.slice(3)
  if (rest[0] === 'actions') {
    const id = rest[1] === 'runs' ? positive(rest[2]) : null
    if (id === null) return { name: 'repo', repo, tab: 'runs' }
    const attempt = rest[3] === 'attempts' ? positive(rest[4]) : null
    if (attempt !== null) return { name: 'run', repo, id, attempt }
    const job = rest[3] === 'job' ? positive(rest[4]) : null
    if (job !== null) return { name: 'run', repo, id, attempt: 0, tab: 'jobs', job }
    return { name: 'run', repo, id, attempt: 0 }
  }
  if (rest[0] === 'pull') {
    const number = positive(rest[1])
    if (number !== null) return { name: 'pr', repo, number }
  }
  return { name: 'repo', repo, tab: 'overview' }
}

/** The place of the Mitoshi view a pasted link of GitHub points at, or null. */
export const githubPlace = (text: string): string | null => {
  const route = githubRoute(text)
  return route === null ? null : href(route)
}
