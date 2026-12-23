import { useIdleRepos } from '../fleet/firstRead'
import { GuidedEmpty, NothingInRange, useWidenAction } from '../onboarding/empty'
import { verdict, type Seen } from './reads'

/** A panel that looked and found nothing to report: a verdict on what was read, which a wider range may change. Where no workflow ever ran it says that instead. */
export const NothingFound = ({ title, why, seen }: { title: string; why: string; seen: Seen }) => {
  const idle = useIdleRepos()
  const widen = useWidenAction()
  if (idle) return <NothingInRange title={title} why={why} />
  return <GuidedEmpty {...verdict(title, why, seen)} action={seen.unread ? null : widen} />
}
