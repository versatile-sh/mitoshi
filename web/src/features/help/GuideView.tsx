import { useEffect, useRef } from 'react'
import { scrollBehavior } from '../../lib/motion'
import { ErrorState, Picker, Skeleton } from '../../ui'
import { useGuideQuery } from './api'
import { GUIDES, guideTitle } from './guides'
import { Markdown } from './Markdown'

const options = GUIDES.map((g) => ({ value: g.slug, text: g.title }))

export type GuideViewProps = {
  slug: string
  anchor: string | null
  onOpen: (slug: string, anchor: string | null) => void
}

/** One bundled guide page rendered in the drawer, with a picker for the other pages. */
export const GuideView = ({ slug, anchor, onOpen }: GuideViewProps) => {
  const { data, isLoading, isError, error, refetch } = useGuideQuery(slug)
  const top = useRef<HTMLDivElement>(null)

  useEffect(() => {
    if (!data) return
    const target = anchor ? document.getElementById(`guide-${anchor}`) : null
    ;(target ?? top.current)?.scrollIntoView({ block: 'start', behavior: scrollBehavior() })
  }, [data, slug, anchor])

  return (
    <div ref={top} className="help-guide">
      <div className="help-guide-bar">
        <Picker
          label="Choose a guide"
          trigger={<span>{guideTitle(slug)}</span>}
          options={options}
          value={slug}
          onSelect={(v) => onOpen(v, null)}
        />
        <span className="muted help-guide-note">Bundled with this build, works offline.</span>
      </div>
      {isLoading ? (
        <Skeleton lines={10} />
      ) : isError || !data ? (
        <ErrorState error={error} onRetry={() => void refetch()} />
      ) : (
        <Markdown blocks={data} onGuide={(next, a) => onOpen(next ?? slug, a)} />
      )}
    </div>
  )
}
