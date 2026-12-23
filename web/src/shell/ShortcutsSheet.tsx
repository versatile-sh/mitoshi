import { Dialog, Kbd } from '../ui'

type Row = { keys: string[]; text: string; join?: string }

type Group = { title: string; rows: Row[] }

const goTo = (key: string, text: string): Row => ({ keys: ['g', key], text })

const groups: Group[] = [
  {
    title: 'Anywhere',
    rows: [
      { keys: ['Ctrl', 'K'], text: 'Search or run a command, ⌘ K on a Mac', join: '+' },
      { keys: ['/'], text: 'Search' },
      { keys: ['['], text: 'Fold or unfold the sidebar' },
      { keys: ['a'], text: 'Ask Mitoshi, when the assistant is on' },
      { keys: ['?'], text: 'Show this sheet' },
      { keys: ['Esc'], text: 'Close a sheet or a menu' },
    ],
  },
  {
    title: 'Timeline and canvas',
    rows: [
      { keys: ['+', '-'], text: 'Zoom in or out', join: 'or' },
      { keys: ['0'], text: 'Fit the whole run' },
    ],
  },
  {
    title: 'Test of a run',
    rows: [
      { keys: ['j'], text: 'Next failure' },
      { keys: ['k'], text: 'Previous failure' },
    ],
  },
  {
    title: 'Go to',
    rows: [
      goTo('o', 'Home'),
      goTo('r', 'Runs'),
      goTo('p', 'Pull requests'),
      goTo('R', 'Repositories'),
      goTo('i', 'Insights'),
      goTo('f', 'Failures'),
      goTo('l', 'Logs'),
      goTo('t', 'Trends'),
      goTo('m', 'Local runs'),
      goTo('s', 'Settings'),
    ],
  },
  {
    title: 'Replay',
    rows: [
      { keys: ['←', '→'], text: 'Step before or after', join: 'or' },
      { keys: ['Home', 'End'], text: 'First or last step', join: 'or' },
      { keys: ['Space'], text: 'Play or pause' },
      { keys: ['b'], text: 'Page before or after the step' },
    ],
  },
  {
    title: 'Search',
    rows: [{ keys: ['Alt', 'S'], text: 'Keep the marked repository as a favourite', join: '+' }],
  },
]

export const ShortcutsSheet = ({ open, onClose }: { open: boolean; onClose: () => void }) => (
  <Dialog open={open} onClose={onClose} title="Keyboard shortcuts" size="wide">
    <div className="shortcuts">
      {groups.map((g) => (
        <section key={g.title} className="shortcut-group">
          <h3>{g.title}</h3>
          <ul>
            {g.rows.map((r) => (
              <li key={r.text} className="shortcut-row">
                <span className="shortcut-keys">
                  {r.keys.map((k, i) => (
                    <span key={k}>
                      {i > 0 ? <span className="muted">{r.join ?? 'then'} </span> : null}
                      <Kbd>{k}</Kbd>
                    </span>
                  ))}
                </span>
                <span>{r.text}</span>
              </li>
            ))}
          </ul>
        </section>
      ))}
    </div>
  </Dialog>
)
