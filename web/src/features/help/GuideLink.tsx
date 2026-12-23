import type { ReactNode } from 'react'
import { projectFile } from '../../lib/docs'
import { openHelp } from './helpStore'

/** Opens a guide here, at a chapter or a row of a table, or at its top. */
export type OpenGuide = (slug: string, at: string | null) => void

const openBeside: OpenGuide = (guide, at) => openHelp({ view: 'guide', guide, anchor: at ?? undefined })

export type GuideLinkProps = {
  slug: string
  at?: string | null
  className?: string
  onGuide?: OpenGuide
  children: ReactNode
}

/** A link to a place in the guides. A plain click opens it beside the page; any other click is the one of the browser, and leads to the same guide in the project. */
export const GuideLink = ({
  slug,
  at = null,
  className = 'goes',
  onGuide = openBeside,
  children,
}: GuideLinkProps) => {
  const [chapter] = at?.split('/') ?? []
  return (
    <a
      className={className}
      href={projectFile(`docs/guide/${slug}.md${chapter ? `#${chapter}` : ''}`)}
      onClick={(e) => {
        if (e.button !== 0 || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return
        e.preventDefault()
        onGuide(slug, at)
      }}
    >
      {children}
    </a>
  )
}
