import { go } from '../../app/navigate'
import { Button, Tip } from '../../ui'
import { settingRow, showSetting } from '../settings/settingAnchor'

export type AddButtonProps = {
  id: string
  label: string
  /** The address that opens the form of a new thing beside the list. */
  to: string
  /** The first row of that form, which is shown again when the form is open already. */
  first: string
  /** True while the form is open. */
  open: boolean
  /** Why this person cannot add one; the button is then greyed out and says it. */
  off: string
}

/** Opens the form of a new thing beside the list, or says why this person cannot add one. */
export const AddButton = ({ id, label, to, first, open, off }: AddButtonProps) => {
  const show = () => {
    const row = open ? settingRow(first) : null
    if (row) showSetting(row)
    else go(to)
  }
  const button = (
    <Button id={id} variant="secondary" icon="plus" disabled={off !== ''} onClick={show}>
      {label}
    </Button>
  )
  return off === '' ? (
    button
  ) : (
    <Tip tip={off} placement="below">
      {button}
    </Tip>
  )
}
