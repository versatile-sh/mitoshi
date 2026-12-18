import { Switch as Root, SwitchThumb } from '@ui-sdk/react/switch'
import type { SwitchProps } from '../Switch'

export type { SwitchProps }

export const Switch = ({ label, checked, onChange }: SwitchProps) => (
  <label data-slot="switch-field">
    <Root checked={checked} onCheckedChange={onChange}>
      <SwitchThumb />
    </Root>
    <span data-slot="switch-label">{label}</span>
  </label>
)
