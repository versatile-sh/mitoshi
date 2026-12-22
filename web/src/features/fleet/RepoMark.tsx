import { useContext } from 'react'
import { ownerOf, shortRepo } from '../../lib/repo'
import { Avatar, OrgScope, type AvatarProps } from '../../ui'
import { isLocalRepo } from './derive'

export type RepoMarkProps = Pick<AvatarProps, 'size'> & { repo: string }

/** The picture of the owner of a repository, or its initials for local runs; nothing inside one organization, where every row would show the same one. */
export const RepoMark = ({ repo, size }: RepoMarkProps) => {
  const org = useContext(OrgScope)
  if (shortRepo(repo, org) !== repo) return null
  return <Avatar name={ownerOf(repo)} github={!isLocalRepo(repo)} {...(size ? { size } : {})} />
}
