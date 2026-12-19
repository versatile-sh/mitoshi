import { useClipboard } from '../../lib/clipboard'
import { Button, Icon, Popover } from '../../ui'
import { exportNote, saveLines, toText } from './exportLines'
import type { LogLine } from './types'

type MenuProps = {
  lines: LogLine[]
  visible: LogLine[]
  total: number
  query: string
  close: () => void
}

const Menu = ({ lines, visible, total, query, close }: MenuProps) => {
  const [copied, copy] = useClipboard()
  return (
    <div className="logs-export">
      <p className="logs-export-note" role="status">
        {exportNote(lines.length, total)}
      </p>
      <Button
        variant="ghost"
        icon="download"
        onClick={() => {
          saveLines(lines, 'ndjson', query, Date.now())
          close()
        }}
      >
        Download .ndjson
      </Button>
      <Button
        variant="ghost"
        icon="download"
        onClick={() => {
          saveLines(lines, 'txt', query, Date.now())
          close()
        }}
      >
        Download .txt
      </Button>
      <Button variant="ghost" icon="copy" onClick={() => void copy(toText(visible))}>
        {copied ? 'Copied' : `Copy ${visible.length} shown`}
      </Button>
    </div>
  )
}

/** The export control of the Lines card: download the loaded lines as NDJSON or text, or copy the ones on screen. */
export const ExportMenu = (props: Omit<MenuProps, 'close'>) => (
  <Popover
    label="Export lines"
    triggerClassName="chip-btn"
    caret={false}
    trigger={
      <>
        <Icon name="download" size={14} />
        <span className="chip-key">Export</span>
      </>
    }
  >
    {(close) => <Menu {...props} close={close} />}
  </Popover>
)
