import type { ReactNode } from 'react'
import { Icon, LinkButton, Menu, MenuItem, Popover } from '../../ui'
import { useExtensionParts } from './parts'
import { fillLink, type LinkValues } from './read'
import type { LinkPage } from './types'

export type ExtensionLinksProps = { on: LinkPage; values: LinkValues }

/** The links that extensions add to one kind of page, as items for a menu; undefined when there are none. One that lacks a value here is left out. */
export const useExtensionItems = ({
  on,
  values,
}: ExtensionLinksProps): ((close: () => void) => ReactNode) | undefined => {
  const links = useExtensionParts()
    .links.filter((l) => l.on.includes(on))
    .flatMap((l) => {
      const to = fillLink(l.url, values)
      return to ? [{ id: l.id, title: l.title, to }] : []
    })
  if (links.length === 0) return undefined
  return (close) =>
    links.map((l) => (
      <MenuItem key={l.id} icon="external" href={l.to} onSelect={close}>
        {l.title}
      </MenuItem>
    ))
}

export type LinksOutProps = ExtensionLinksProps & {
  href: string | null | undefined
  label: string
  children?: ReactNode
}

const OTHERS = 'Open in another tool'

/** The way from a head to the same thing on GitHub, joined to a menu with the links that extensions add: the head takes the same room however many there are. */
export const LinksOut = ({ on, values, href, label, children }: LinksOutProps) => {
  const items = useExtensionItems({ on, values })
  const github = href ? (
    <LinkButton href={href} icon="external" external label={label}>
      {children}
    </LinkButton>
  ) : null
  if (!items) return github
  return (
    <div className="joined">
      {github}
      <Popover
        label={OTHERS}
        tip={OTHERS}
        tipPlacement="below"
        placement="end"
        trigger={github ? null : <Icon name="external" />}
      >
        {(close) => <Menu label={OTHERS}>{items(close)}</Menu>}
      </Popover>
    </div>
  )
}
