import { Component, type ErrorInfo, type ReactNode } from 'react'

export type BoundaryFallback = (failure: { error: unknown; reset: () => void }) => ReactNode

export type BoundaryProps = {
  children: ReactNode
  fallback: ReactNode | BoundaryFallback
  resetKey?: unknown
  onError?: (error: unknown) => void
}

type BoundaryState = { failed: boolean; error: unknown; key: unknown }

/** Catches render and chunk-load errors of its subtree; a change of `resetKey` clears the failure. */
export class Boundary extends Component<BoundaryProps, BoundaryState> {
  public override state: BoundaryState = { failed: false, error: null, key: this.props.resetKey }

  public static getDerivedStateFromError(error: unknown): Partial<BoundaryState> {
    return { failed: true, error }
  }

  public static getDerivedStateFromProps(
    props: BoundaryProps,
    state: BoundaryState,
  ): Partial<BoundaryState> | null {
    return props.resetKey === state.key ? null : { failed: false, error: null, key: props.resetKey }
  }

  public override componentDidCatch(error: unknown, _info: ErrorInfo): void {
    this.props.onError?.(error)
  }

  private readonly reset = (): void => {
    this.setState({ failed: false, error: null })
  }

  public override render(): ReactNode {
    if (!this.state.failed) return this.props.children
    const { fallback } = this.props
    return typeof fallback === 'function'
      ? fallback({ error: this.state.error, reset: this.reset })
      : fallback
  }
}
