import type { ReactNode } from 'react'

export type CollapseProps = { open: boolean; id?: string; appear?: boolean; children: ReactNode }

/** Opens and closes a block with an animated height; closed content stays mounted but inert. */
export const Collapse = ({ open, id, appear = false, children }: CollapseProps) => (
  <div className="collapse" data-open={open} id={id} {...(appear ? { 'data-appear': '' } : {})}>
    <div className="collapse-inner" inert={!open}>
      {children}
    </div>
  </div>
)
