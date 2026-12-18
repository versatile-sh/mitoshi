import { useContext } from 'react'
import { nameOf, ownerOf } from '../lib/repo'
import { OrgScope } from './OrgScope'

/** A repository as muted `owner/` then its name; inside its own organization, and with no owner, the name alone. */
export const RepoName = ({ repo }: { repo: string }) => {
  const org = useContext(OrgScope)
  const inside = org !== '' && ownerOf(repo).toLowerCase() === org.toLowerCase()
  return (
    <>
      {repo.includes('/') && !inside ? <span className="dt-owner">{ownerOf(repo)}/</span> : null}
      {nameOf(repo)}
    </>
  )
}
