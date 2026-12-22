import { href } from '../../app/route'
import { asRecord, list, str, texts } from '../../model/read'

/** A repository whose badge the server gives to anybody, with the only branches and workflows an address may name. */
export type OpenBadge = { repo: string; branches: string[]; workflows: string[] }

/** What a badge is about: no branch is the default one, and no workflow is any of them. */
export type BadgePick = { branch: string; workflow: string }

/** The open badges in the configuration of the server. */
export const readBadges = (config: unknown): OpenBadge[] =>
  list(asRecord(config)['badges']).map((b) => ({
    repo: str(b['repo']),
    branches: texts(b['branches']),
    workflows: texts(b['workflows']),
  }))

/** Where the server gives the picture, from the address of the page. */
export const badgePath = (repo: string, { branch, workflow }: BadgePick): string => {
  const q = new URLSearchParams()
  if (branch) q.set('branch', branch)
  if (workflow) q.set('workflow', workflow)
  const asked = q.toString()
  return `badge/${repo}.svg${asked ? `?${asked}` : ''}`
}

/** The Markdown that shows a badge and opens the end-to-end tests of its repository. */
export const badgeMarkdown = (
  repo: string,
  pick: BadgePick,
  at: Pick<Location, 'origin' | 'pathname'>,
): string => {
  const page = `${at.origin}${at.pathname}`
  const picture = new URL(badgePath(repo, pick), page).href
  return `[![Browser tests](${picture})](${page}${href({ name: 'e2e', repo })})`
}

/** The lines that open the badge of a repository in the configuration file. */
export const badgeYaml = (repo: string): string => `badges:\n  - { repo: ${repo} }`
