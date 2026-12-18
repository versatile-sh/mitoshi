import { Drawer as Root, DrawerBackdrop, DrawerContent } from '@ui-sdk/react/drawer'
import type { DrawerProps } from '../Drawer'

export type { DrawerProps }

export const Drawer = ({ open, onClose, label, children }: DrawerProps) => (
  <Root
    open={open}
    side="start"
    onOpenChange={(next) => {
      if (!next) onClose()
    }}
  >
    <DrawerBackdrop />
    <DrawerContent aria-label={label}>{children}</DrawerContent>
  </Root>
)
