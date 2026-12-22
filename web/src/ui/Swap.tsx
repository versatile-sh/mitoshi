import { Component, createRef, type ReactNode } from 'react'
import { prefersReducedMotion } from '../lib/motion'
import { SHIFT, wayOf } from './crossfade'
import { enter, ghostOf, leave, shownBy, type Ghost } from './ghost'

/** `on` names what is shown; `order` lists its values as they stand on screen, so the content moves the way the reader went. */
export type SwapProps = {
  on: string
  order?: readonly string[]
  className?: string
  children?: ReactNode
}

type Before = { ghost: Ghost | null; height: number; opacity: number }

/** Fades its content over when `on` changes, old and new at once, and never gets shorter, so what is under it stays in place.
 * The old content is a still copy: the new one is there, readable and clickable, from the first frame. */
export class Swap extends Component<SwapProps> {
  private readonly box = createRef<HTMLDivElement>()
  private readonly now = createRef<HTMLDivElement>()
  private coming: Animation | null = null
  private drop: (() => void) | null = null
  private watch: ResizeObserver | null = null
  private width = 0

  public override componentDidMount(): void {
    const box = this.box.current
    if (!box || typeof ResizeObserver === 'undefined') return
    this.width = box.clientWidth
    this.watch = new ResizeObserver(() => {
      if (box.clientWidth === this.width) return
      this.width = box.clientWidth
      box.style.removeProperty('min-block-size')
    })
    this.watch.observe(box)
  }

  public override getSnapshotBeforeUpdate(before: Readonly<SwapProps>): Before | null {
    const box = this.box.current
    const now = this.now.current
    if (!box || !now || before.on === this.props.on) return null
    const height = box.offsetHeight
    const opacity = shownBy(now, this.coming)
    this.drop?.()
    this.coming?.cancel()
    return { ghost: prefersReducedMotion() ? null : ghostOf(now), height, opacity }
  }

  public override componentDidUpdate(before: Readonly<SwapProps>, _: unknown, was: Before | null): void {
    const box = this.box.current
    const now = this.now.current
    if (!was || !box || !now) return
    if (box.offsetHeight < was.height) box.style.minBlockSize = `${was.height}px`
    if (prefersReducedMotion()) return
    const way = wayOf(before.on, this.props.on, this.props.order) * SHIFT
    this.coming = enter(now, way)
    if (!was.ghost) return
    was.ghost.el.classList.add('swap-ghost')
    this.drop = leave(was.ghost, box, -way, was.opacity)
  }

  public override componentWillUnmount(): void {
    this.watch?.disconnect()
    this.drop?.()
  }

  public override render(): ReactNode {
    const { className, children } = this.props
    return (
      <div ref={this.box} className={className ? `swap ${className}` : 'swap'}>
        <div ref={this.now} className="swap-now">
          {children}
        </div>
      </div>
    )
  }
}
