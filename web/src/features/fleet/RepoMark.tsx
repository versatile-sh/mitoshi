import { ownerOf } from '../../lib/repo'
import { Avatar, type AvatarProps } from '../../ui'
import { isLocalRepo } from './derive'

export type RepoMarkProps = Pick<AvatarProps, 'size'> & { repo: string }

/** The mark of a repository: the picture of its owner, or the initials of the owner for local runs. */
export const RepoMark = ({ repo, size }: RepoMarkProps) => {
  return <Avatar name={ownerOf(repo)} github={!isLocalRepo(repo)} {...(size ? { size } : {})} />
}
