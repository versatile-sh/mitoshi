/** The owner of an `owner/name` repository; a name without a slash is its own owner. */
export const ownerOf = (repo: string): string =>
  repo.includes('/') ? repo.slice(0, repo.indexOf('/')) : repo

/** The name of an `owner/name` repository, without the owner. */
export const nameOf = (repo: string): string =>
  repo.includes('/') ? repo.slice(repo.indexOf('/') + 1) : repo

/** The name of a repository inside its own organization, `owner/name` anywhere else. */
export const shortRepo = (repo: string, org: string): string =>
  org !== '' && ownerOf(repo).toLowerCase() === org.toLowerCase() ? nameOf(repo) : repo
