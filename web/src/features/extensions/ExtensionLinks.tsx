import { LinkButton, MenuItem } from '../../ui'
import { fillLink, type LinkValues } from './read'
import type { LinkPage } from './types'
import { useExtensionParts } from './parts'

export type ExtensionLinksProps = { on: LinkPage; values: LinkValues }

const useLinks = ({ on, values }: ExtensionLinksProps): { id: string; title: string; to: string }[] =>
  useExtensionParts()
    .links.filter((l) => l.on.includes(on))
    .flatMap((l) => {
      const to = fillLink(l.url, values)
      return to ? [{ id: l.id, title: l.title, to }] : []
    })

/** The links that extensions add to one kind of page; one that lacks a value here is left out. */
export const ExtensionLinks = (props: ExtensionLinksProps) =>
  useLinks(props).map((l) => (
    <LinkButton key={l.id} href={l.to} icon="external" external>
      {l.title}
    </LinkButton>
  ))

/** The same links as items of a menu, for a head that has no room for them on a phone. */
export const ExtensionItems = ({ on, values, onSelect }: ExtensionLinksProps & { onSelect: () => void }) =>
  useLinks({ on, values }).map((l) => (
    <MenuItem key={l.id} icon="external" href={l.to} onSelect={onSelect}>
      {l.title}
    </MenuItem>
  ))
