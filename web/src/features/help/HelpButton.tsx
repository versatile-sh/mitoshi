import { Button } from '../../ui'
import { openHelp } from './helpStore'

/** The top bar "?" that opens the help drawer. */
export const HelpButton = () => (
  <Button
    id="help-button"
    className="topbar-extra"
    variant="ghost"
    icon="help"
    aria-label="Help, setup guide and page tour"
    aria-haspopup="dialog"
    onClick={() => openHelp()}
  />
)
