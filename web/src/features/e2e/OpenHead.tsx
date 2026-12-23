import type { ReactNode } from 'react'
import { Button } from '../../ui'
import './opened.css'

type OpenHeadProps = {
  icon?: ReactNode
  name: ReactNode
  marks?: ReactNode
  place: ReactNode
  tools?: ReactNode
  menu?: ReactNode
  context?: string
  closeLabel?: string
  onClose?: (() => void) | undefined
  children?: ReactNode
}

/** The head of what a list opened, the same wherever it is open: its name with its marks and what can be done with it, then where it belongs. A narrow one gives `tools` a row of their own and keeps the `menu` beside the name; `context` is the address of what it names, for the right button. */
export const OpenHead = ({
  icon,
  name,
  marks,
  place,
  tools,
  menu,
  context,
  closeLabel = 'Close',
  onClose,
  children,
}: OpenHeadProps) => (
  <header className="e2e-one-head">
    <div className="e2e-one-top">
      {icon ? <span className="e2e-one-icon">{icon}</span> : null}
      <div className="e2e-one-name" data-context={context}>
        {name}
        {marks ? <span className="e2e-signs is-wrapping">{marks}</span> : null}
      </div>
      {tools ? <div className="e2e-one-tools">{tools}</div> : null}
      {menu}
      {onClose ? <Button variant="ghost" icon="x" aria-label={closeLabel} onClick={onClose} /> : null}
    </div>
    <p className="e2e-sub muted">{place}</p>
    {children}
  </header>
)
