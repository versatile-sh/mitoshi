import { useId, type ReactNode } from 'react'

export const Tip = ({ tip, children }: { tip: ReactNode; children: ReactNode }) => {
  const id = useId()
  return (
    <span className="tip-anchor" tabIndex={0} aria-describedby={id}>
      {children}
      <span role="tooltip" id={id} className="tip">
        {tip}
      </span>
    </span>
  )
}
