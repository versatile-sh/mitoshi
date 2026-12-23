import { Drawer as Root, DrawerBackdrop, DrawerContent } from '@ui-sdk/react/drawer'
import type { DrawerProps } from '../Drawer'
import { useKept } from '../useKept'
import { useStillUnderPress } from './stillUnderPress'
import './sdk.css'

export const Drawer = ({
  open,
  onClose,
  label,
  side = 'start',
  className,
  initialFocus,
  children,
}: DrawerProps) => {
  const shown = useKept(open, children)
  const still = useStillUnderPress()
  return (
    <Root
      open={open}
      side={side}
      onOpenChange={(next) => {
        if (!next) onClose()
      }}
    >
      <DrawerBackdrop />
      <DrawerContent
        aria-label={label}
        data-edge={side}
        {...still}
        {...(initialFocus ? { initialFocus } : {})}
        className={['drawer', className ?? ''].filter(Boolean).join(' ')}
      >
        {shown}
      </DrawerContent>
    </Root>
  )
}
