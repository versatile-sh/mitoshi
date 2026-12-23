import { useConfig } from '../../app/config'
import { useDelivery } from './deliveryApi'
import { nameDeploy, useNamed, type Named } from './named'

const NOTHING: Named = {}

/** The delivery of every repository or of one, counted from the deploys that were named in this browser, and the way to name another; `keeps` is false with sample data, which remembers none. */
export const useKeptDelivery = (only?: string, deploy?: string) => {
  const isDemo = useConfig().mode === 'demo'
  const kept = useNamed()
  const named = isDemo ? NOTHING : kept
  const delivery = useDelivery(only, only ? (deploy ?? named[only]) : undefined, named)
  const keep = (repo: string, text: string | null): void => {
    if (!isDemo) nameDeploy(repo, text)
  }
  return { delivery, named, keep, keeps: !isDemo }
}
