import { Dialog, Kbd } from '../ui'

type Row = { keys: string[]; text: string }

const rows: Row[] = [
  { keys: ['g', 'o'], text: 'Go to Overview' },
  { keys: ['g', 'r'], text: 'Go to Runs of the current repository' },
  { keys: ['g', 'p'], text: 'Go to Pull requests of the current repository' },
  { keys: ['/'], text: 'Search repositories' },
  { keys: ['?'], text: 'Show this sheet' },
  { keys: ['Esc'], text: 'Close a sheet or leave a field' },
]

export const ShortcutsSheet = ({ open, onClose }: { open: boolean; onClose: () => void }) => (
  <Dialog open={open} onClose={onClose} title="Keyboard shortcuts">
    <ul className="shortcut-list">
      {rows.map((r) => (
        <li key={r.text} className="shortcut-row">
          <span className="shortcut-keys">
            {r.keys.map((k, i) => (
              <span key={k}>
                {i > 0 ? <span className="muted"> then </span> : null}
                <Kbd>{k}</Kbd>
              </span>
            ))}
          </span>
          <span>{r.text}</span>
        </li>
      ))}
    </ul>
  </Dialog>
)
