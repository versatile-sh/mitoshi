import { Component, createRef, type ReactNode } from 'react'
import { EASE, MOTION, prefersReducedMotion } from '../lib/motion'
import { ghostOf, leave, type Ghost } from './ghost'

/** `on` names what is shown; `order` lists its values as they stand on screen, so the content moves the way the reader went. */
export type SwapProps = {
  on: string
  order?: readonly string[]
  className?: string
  children?: ReactNode
}

type Before = { ghost: Ghost | null; height: number }

const SHIFT = 10

/** Which way a change goes along an order: 1 forward, -1 back, 0 when the two have no order. */
export const wayOf = (from: string, to: string, order: readonly string[] | undefined): number => {
  const a = order?.indexOf(from) ?? -1
  const b = order?.indexOf(to) ?? -1
  return a < 0 || b < 0 ? 0 : Math.sign(b - a)
}

/** Fades its content over when `on` changes, old and new at once, and never gets shorter, so what is under it stays in place.
 * The old content is a still copy: the new one is there, readable and clickable, from the first frame. */
export class Swap extends Component<SwapProps> {
  private readonly box = createRef<HTMLDivElement>()
  private readonly now = createRef<HTMLDivElement>()
  private running: Animation[] = []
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
    for (const a of this.running) a.cancel()
    this.running = []
    return { ghost: prefersReducedMotion() ? null : ghostOf(now), height }
  }

  public override componentDidUpdate(before: Readonly<SwapProps>, _: unknown, was: Before | null): void {
    const box = this.box.current
    const now = this.now.current
    if (!was || !box || !now) return
    if (box.offsetHeight < was.height) box.style.minBlockSize = `${was.height}px`
    if (prefersReducedMotion()) return
    const way = wayOf(before.on, this.props.on, this.props.order) * SHIFT
    if (was.ghost) {
      was.ghost.el.classList.add('swap-ghost')
      this.running.push(
        leave(was.ghost, box, [{ opacity: 1 }, { opacity: 0, transform: `translateX(${-way}px)` }], {
          duration: MOTION.out,
          easing: EASE.settle,
        }),
      )
    }
    this.running.push(
      now.animate(
        [
          { opacity: 0, transform: `translateX(${way}px)` },
          { opacity: 1, transform: 'none' },
        ],
        {
          duration: MOTION.settle,
          easing: EASE.settle,
        },
      ),
    )
  }

  public override componentWillUnmount(): void {
    this.watch?.disconnect()
    for (const a of this.running) a.cancel()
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
