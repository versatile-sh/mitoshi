import { Dialog, Kbd } from '../ui'
import { shortcutGroups } from './shortcutList'
import { isMac } from './shortcuts'

const groups = shortcutGroups(isMac)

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
