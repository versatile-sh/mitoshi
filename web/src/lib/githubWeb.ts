type Origin = { repo: string; url?: string | undefined }

let ours = 'https://github.com'

/** Tells the page at its start which GitHub its repositories are on; without an address that is github.com. */
export const setGitHubWeb = (web = 'https://github.com'): void => {
  ours = web
}

/** Whether the host of a link is the GitHub of this server. */
export const isOurGitHub = (host: string): boolean => {
  const own = new URL(ours).host
  return host === own || (own === 'github.com' && host === 'www.github.com')
}

/** The address of a repository on the GitHub its runs come from, an Enterprise server included. */
export const repoWeb = ({ repo, url }: Origin): string =>
  url?.includes('/actions/') ? (url.split('/actions/')[0] ?? '') : `${ours}/${repo}`

export const commitWeb = (run: Origin, sha: string): string => `${repoWeb(run)}/commit/${sha}`

export const branchWeb = (run: Origin, branch: string): string =>
  `${repoWeb(run)}/tree/${branch.split('/').map(encodeURIComponent).join('/')}`
