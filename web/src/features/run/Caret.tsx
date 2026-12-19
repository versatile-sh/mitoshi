import { Icon } from '../../ui'

/** The one disclosure chevron: it points down open and is turned a quarter by CSS when closed. */
export const Caret = ({ open }: { open: boolean }) => (
  <Icon name="chevron-down" className={open ? 'row-caret' : 'row-caret is-closed'} />
)
