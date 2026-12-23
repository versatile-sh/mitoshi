import { Icon, type IconName } from './Icon'

const ARROWS: Readonly<Record<string, IconName>> = {
  Up: 'arrow-up',
  Down: 'arrow-down',
  Left: 'arrow-left',
  Right: 'arrow-right',
}

/** A key of the keyboard; `Up`, `Down`, `Left` and `Right` are drawn as the arrow on it. */
export const Kbd = ({ children }: { children: string }) => {
  const arrow = ARROWS[children]
  return <kbd className="kbd">{arrow ? <Icon name={arrow} size={12} label={children} /> : children}</kbd>
}
