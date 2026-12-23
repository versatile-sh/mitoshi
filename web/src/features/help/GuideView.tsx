import { ErrorState, Picker, Skeleton, type PickerOption } from '../../ui'
import { useGuideQuery } from './api'
import { GUIDES } from './guides'
import type { OpenGuide } from './GuideLink'
import { Markdown } from './Markdown'
import { placeNamed, textOf, type Block } from './markdown'
import { useShownPlace } from './useShownPlace'

const options: PickerOption[] = GUIDES.map(({ slug, title, group }) => ({ value: slug, text: title, group }))

const titleOf = (slug: string): string => GUIDES.find((guide) => guide.slug === slug)?.title ?? slug

const isTitle = (block: Block): boolean => block.t === 'heading' && block.level === 1

const chaptersOf = (blocks: readonly Block[]): PickerOption[] =>
  blocks.flatMap((block) => {
    if (block.t !== 'heading' || isTitle(block) || block.level > 3) return []
    const text = textOf(block.c)
    const label = block.level === 3 ? { label: <span className="help-part">{text}</span> } : {}
    return [{ value: block.id, text, ...label }]
  })

/** The guide on screen by its name, which opens the list of all of them, and the way to each of its chapters. */
export const GuideBar = ({ slug, onOpen }: { slug: string; onOpen: OpenGuide }) => {
  const { data } = useGuideQuery(slug)
  const title = titleOf(slug)
  const chapters = chaptersOf(data ?? [])
  return (
    <div className="help-bar">
      <Picker
        label="Choose a guide"
        trigger={<span className="help-bar-name">{title}</span>}
        triggerName={`Guide: ${title}`}
        options={options}
        value={slug}
        onSelect={(next) => onOpen(next, null)}
        searchable
        placeholder="Find a guide"
        emptyText="No guide has this name"
      />
      {chapters.length > 1 ? (
        <Picker
          label="Chapters"
          trigger={<span>Chapters</span>}
          options={chapters}
          onSelect={(at) => onOpen(slug, at)}
        />
      ) : null}
    </div>
  )
}

export type GuideViewProps = {
  slug: string
  anchor: string | null
  onOpen: OpenGuide
}

/** One bundled guide in the drawer. Its name stands in the bar above it and is not written twice. */
export const GuideView = ({ slug, anchor, onOpen }: GuideViewProps) => {
  const { data, isLoading, isError, error, refetch } = useGuideQuery(slug)
  const blocks = data?.filter((block) => !isTitle(block))
  const at = blocks && anchor ? placeNamed(blocks, anchor) : null
  const top = useShownPlace<HTMLElement>(blocks ? at && `guide-${at}` : undefined)

  return (
    <article ref={top} className="help-guide" aria-label={titleOf(slug)}>
      {isLoading ? (
        <Skeleton lines={10} />
      ) : isError || !blocks ? (
        <ErrorState error={error} onRetry={() => void refetch()} />
      ) : (
        <Markdown slug={slug} blocks={blocks} onGuide={onOpen} />
      )}
    </article>
  )
}
