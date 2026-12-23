import { lazyOverlay } from './lazy'
import type { PickerProps } from './Picker'

export type PickerListProps = Pick<
  PickerProps,
  'label' | 'options' | 'value' | 'onSelect' | 'searchable' | 'placeholder' | 'emptyText'
> & { open: boolean }

/** The list of a `Picker` without its button, for a menu that is open already. */
export const PickerList = lazyOverlay<PickerListProps>(() => import('./sdk/Picker').then((m) => m.PickerList))
