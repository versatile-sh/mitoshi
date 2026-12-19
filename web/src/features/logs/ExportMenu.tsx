import { useClipboard } from '../../lib/clipboard'
import { Icon, Menu, MenuItem, Popover } from '../../ui'
import { exportNote, saveLines, toText } from './exportLines'
import type { LogLine } from './types'

type BodyProps = {
  lines: LogLine[]
  visible: LogLine[]
  total: number
  query: string
  close: () => void
}

const ExportBody = ({ lines, visible, total, query, close }: BodyProps) => {
  const [copied, copy] = useClipboard()
  return (
    <div className="logs-export">
      <p className="logs-export-note" role="status">
        {exportNote(lines.length, total)}
      </p>
      <Menu label="Export lines">
        <MenuItem
          icon="download"
          onSelect={() => {
            saveLines(lines, 'ndjson', query, Date.now())
            close()
          }}
        >
          Download .ndjson
        </MenuItem>
        <MenuItem
          icon="download"
          onSelect={() => {
            saveLines(lines, 'txt', query, Date.now())
            close()
          }}
        >
          Download .txt
        </MenuItem>
        <MenuItem icon="copy" onSelect={() => void copy(toText(visible))}>
          {copied ? 'Copied' : `Copy ${visible.length} shown`}
        </MenuItem>
      </Menu>
    </div>
  )
}

/** The export control of the Lines card: download the loaded lines as NDJSON or text, or copy the ones on screen. */
export const ExportMenu = (props: Omit<BodyProps, 'close'>) => (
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
    {(close) => <ExportBody {...props} close={close} />}
  </Popover>
)
