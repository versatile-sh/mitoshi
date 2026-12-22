import { Component, type RefObject } from 'react'
import { carry, hold, wayOf, type Held } from './crossfade'

export type CarryProps = {
  on: string
  order?: readonly string[]
  from?: RefObject<HTMLElement | null>
  region: (from: HTMLElement | null) => HTMLElement | null
}

/** Where a switch shows what it switches: its own panel, else the open tab, the open sheet or the page. */
export const regionOf = (from: Element | null): HTMLElement | null =>
  from?.closest<HTMLElement>('.cell') ??
  from?.closest<HTMLElement>("[role='tabpanel']") ??
  from?.closest<HTMLElement>("[role='dialog'], main, .page") ??
  null

/** Draws nothing; when `on` changes, whatever its region swaps in the same commit fades over, toward the side the change went to in `order`. */
export class Carry extends Component<CarryProps> {
  public override getSnapshotBeforeUpdate(before: Readonly<CarryProps>): Held | null {
    if (before.on === this.props.on) return null
    return hold(before.region(before.from?.current ?? null))
  }

  public override componentDidUpdate(before: Readonly<CarryProps>, _: unknown, held: Held | null): void {
    if (!held) return
    const way = wayOf(before.on, this.props.on, this.props.order)
    queueMicrotask(() => carry(held, way))
  }

  public override render(): null {
    return null
  }
}
