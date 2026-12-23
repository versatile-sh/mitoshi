import { useEffect, useLayoutEffect, useRef, type ReactNode } from 'react'
import { panelParam, useLarge } from '../lib/panelLink'
import { PanelHead, type SeeAll } from './PanelHead'
import { PanelMenu, type PanelAction } from './PanelMenu'
import { isLeftOut, usePanelPlace } from './PanelPlace'
import { Restore, restoreOnEscape } from './Restore'
import { RunPanelMenu, type PanelTools } from './RunPanelMenu'
import { markWayTo } from './wayTo'

export type PanelSize = 's' | 'm' | 'l' | 'fill' | 'grow'

/** The height contract of a panel: `s`, `m` or `l` caps the scrolling body at 16, 24 or 32 rem (default `l`); `fill` takes what is left of the screen and scrolls inside; `grow` ends a page that scrolls, with all of its content and at least to the bottom of the screen; `flow` lifts the cap and must say why. */
export type PanelSizing = { size?: PanelSize; reason?: undefined } | { size: 'flow'; reason: string }

export type CellProps = PanelSizing & {
  title: string
  meta?: ReactNode
  metaReserve?: string | undefined
  info?: ReactNode
  actions?: ReactNode
  data?: unknown
  more?: readonly PanelAction[] | undefined
  menu?: PanelTools
  seeAll?: SeeAll
  span?: 'wide' | 'full' | 'narrow'
  scroll?: boolean
  body?: 'tile' | 'list' | 'chart'
  stale?: boolean
  /** True while the body still shows the answer to the choice before, which mutes it. */
  busy?: boolean
  /** A bar under the body that stays in view: what is so now, and what can be done about it. */
  foot?: ReactNode
  children: ReactNode
  id?: string
}

export const Cell = ({
  title: named,
  meta,
  metaReserve,
  info,
  actions,
  data,
  more,
  menu,
  seeAll,
  size = 'l',
  reason,
  span = 'narrow',
  scroll,
  body,
  stale,
  busy,
  foot,
  children,
  id: own,
}: CellProps) => {
  const ref = useRef<HTMLElement>(null)
  const place = usePanelPlace()
  const id = place?.id ?? own
  const title = place?.title ?? named
  const isBare = place?.bare === true
  const linked = id !== undefined && panelParam() === id
  const large = useLarge(place ? undefined : id)
  useEffect(() => {
    if (linked) ref.current?.scrollIntoView({ block: 'nearest' })
  }, [linked])
  useLayoutEffect(
    function tellThePageOfIt() {
      return large && ref.current ? markWayTo(ref.current) : undefined
    },
    [large],
  )
  if (isLeftOut(place, own)) return null
  const tools =
    id && !isBare ? (
      menu ? (
        <RunPanelMenu id={id} title={title} target={ref} tools={menu} />
      ) : (
        <PanelMenu id={id} title={title} target={ref} data={data} more={more} />
      )
    ) : undefined
  return (
    <section
      ref={ref}
      id={id}
      data-panel-size={place || large ? 'fill' : size}
      data-panel-reason={reason}
      data-large={large ? '' : undefined}
      onKeyDown={large ? restoreOnEscape : undefined}
      className={`cell cell-${span}${scroll ? ' cell-scroll' : ''}${linked ? ' is-linked' : ''}${busy ? ' is-busy' : ''}`}
      aria-labelledby={id && !isBare ? `${id}-title` : undefined}
    >
      {isBare ? null : (
        <PanelHead
          id={id}
          title={title}
          about={place?.about}
          leavesOut={place?.leavesOut}
          info={info}
          meta={meta}
          metaReserve={metaReserve}
          actions={
            large ? (
              <>
                {actions}
                <Restore panel={ref} />
              </>
            ) : (
              actions
            )
          }
          seeAll={seeAll}
          menu={tools}
          stale={stale ?? false}
        />
      )}
      <div
        className={body ? `cell-body cell-body-${body}` : 'cell-body'}
        data-layout-ignore={isBare ? 'a picture of the panel ends at its frame' : undefined}
      >
        {children}
      </div>
      {foot}
    </section>
  )
}
