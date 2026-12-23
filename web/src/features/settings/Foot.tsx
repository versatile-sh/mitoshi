import type { ReactNode, Ref } from 'react'

export type FootProps = {
  /** What the bar is about, for a screen reader. */
  label: string
  id?: string
  rowRef?: Ref<HTMLDivElement>
  tone?: 'danger' | 'ok' | 'pending' | undefined
  state: ReactNode
  /** One more action for the whole section, at the end of the bar. */
  more?: ReactNode
  children: ReactNode
}

const tones = { danger: ' is-danger', ok: ' is-ok', pending: ' st-pending' }

/** The bar under a section of Settings, which stays in view: what is so now, and what can be done about it under the column of the controls. */
export const Foot = ({ label, id, rowRef, tone, state, more, children }: FootProps) => (
  <div className="st-foot" role="group" aria-label={label}>
    <div className="st-foot-grid">
      <div className="st-foot-row" ref={rowRef} {...(id ? { id } : {})}>
        <p className={`st-foot-state${tone ? tones[tone] : ''}`} role="status">
          {state}
        </p>
        <div className="st-foot-acts">{children}</div>
        {more ? <div className="st-foot-more">{more}</div> : null}
      </div>
    </div>
  </div>
)
