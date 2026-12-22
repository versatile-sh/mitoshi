import { Dialog, Kbd } from '../ui'

type Row = { keys: string[]; text: string; join?: string }

const rows: Row[] = [
  { keys: ['Ctrl', 'K'], text: 'Open the command palette (⌘ K on a Mac)', join: '+' },
  { keys: ['/'], text: 'Search or jump to anything' },
  { keys: ['g', 'o'], text: 'Go to Home' },
  { keys: ['g', 'r'], text: 'Go to Runs of the current repository' },
  { keys: ['g', 'p'], text: 'Go to Pull requests of the current repository' },
  { keys: ['g', 'R'], text: 'Go to Repositories' },
  { keys: ['g', 'i'], text: 'Go to Insights' },
  { keys: ['g', 'f'], text: 'Go to Failures' },
  { keys: ['g', 'l'], text: 'Go to Logs' },
  { keys: ['g', 't'], text: 'Go to Trends' },
  { keys: ['g', 'm'], text: 'Go to Local runs' },
  { keys: ['g', 's'], text: 'Go to Settings' },
  { keys: ['j'], text: 'On a test of a run, go to the next failure' },
  { keys: ['k'], text: 'On a test of a run, go to the previous failure' },
  { keys: ['←', '→'], text: 'In a replay, go to the step before or after', join: 'or' },
  { keys: ['Home', 'End'], text: 'In a replay, go to the first or the last step', join: 'or' },
  { keys: ['Space'], text: 'In a replay, play or pause' },
  { keys: ['b'], text: 'In a replay, change between the page before and after the step' },
  { keys: ['a'], text: 'Ask Mitoshi, when the assistant is turned on' },
  {
    keys: ['Alt', 'S'],
    text: 'In the command palette, add or remove the highlighted repository from favourites',
    join: '+',
  },
  { keys: ['['], text: 'Collapse or expand the sidebar' },
  { keys: ['?'], text: 'Show this sheet' },
  { keys: ['Esc'], text: 'Close a sheet or a menu' },
]

export const ShortcutsSheet = ({ open, onClose }: { open: boolean; onClose: () => void }) => (
  <Dialog open={open} onClose={onClose} title="Keyboard shortcuts">
    <ul className="shortcut-list">
      {rows.map((r) => (
        <li key={r.text} className="shortcut-row">
          <span className="shortcut-keys">
            {r.keys.map((k, i) => (
              <span key={k}>
                {i > 0 ? <span className="muted"> {r.join ?? 'then'} </span> : null}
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
