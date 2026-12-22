import './performance.css'

/** The small print of a panel: what its figures were counted from. Empty sentences are left out. */
export const Evidence = ({ lines }: { lines: readonly string[] }) => {
  const said = lines.filter(Boolean)
  return said.length > 0 ? <p className="pf-note">{said.join(' ')}</p> : null
}
