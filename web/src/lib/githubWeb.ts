type Origin = { repo: string; url?: string | undefined }

/** The address of a repository on the GitHub its runs come from, an Enterprise server included. */
export const repoWeb = ({ repo, url }: Origin): string =>
  url?.includes('/actions/') ? (url.split('/actions/')[0] ?? '') : `https://github.com/${repo}`

export const commitWeb = (run: Origin, sha: string): string => `${repoWeb(run)}/commit/${sha}`

export const branchWeb = (run: Origin, branch: string): string =>
  `${repoWeb(run)}/tree/${branch.split('/').map(encodeURIComponent).join('/')}`
