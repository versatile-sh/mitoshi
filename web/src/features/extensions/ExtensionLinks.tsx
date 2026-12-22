import { LinkButton } from '../../ui'
import { fillLink, type LinkValues } from './read'
import type { LinkPage } from './types'
import { useExtensionParts } from './parts'

/** The links that extensions add to one kind of page; one that lacks a value here is left out. */
export const ExtensionLinks = ({ on, values }: { on: LinkPage; values: LinkValues }) => {
  const { links } = useExtensionParts()
  return links
    .filter((l) => l.on.includes(on))
    .map((l) => {
      const to = fillLink(l.url, values)
      return to ? (
        <LinkButton key={l.id} href={to} icon="external" external>
          {l.title}
        </LinkButton>
      ) : null
    })
}
