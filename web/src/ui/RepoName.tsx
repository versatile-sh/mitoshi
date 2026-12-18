import { nameOf, ownerOf } from '../lib/repo'

/** A repository as muted `owner/` then its name; one that has no owner shows the name alone. */
export const RepoName = ({ repo }: { repo: string }) => (
  <>
    {repo.includes('/') ? <span className="dt-owner">{ownerOf(repo)}/</span> : null}
    {nameOf(repo)}
  </>
)
