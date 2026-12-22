import type { ReactNode } from 'react'
import { Button, CopyButton } from '../../ui'

/** The whole of a chosen row under its list; `text` is what the copy button takes. */
export const More = ({
  title,
  text,
  onClose,
  children,
}: {
  title: string
  text: string
  onClose: () => void
  children: ReactNode
}) => (
  <section className="replay-more" aria-label={title}>
    <header className="replay-more-head">
      <h3 className="replay-more-title">{title}</h3>
      <CopyButton text={text} subject={title.toLowerCase()} />
      <Button variant="ghost" icon="x" aria-label="Close" onClick={onClose} />
    </header>
    <div className="replay-more-body">{children}</div>
  </section>
)
