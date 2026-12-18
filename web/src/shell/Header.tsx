import type { ReactNode } from 'react'
import type { LiveState } from '../api/live'

export type HeaderProps = { crumbs?: ReactNode; live?: ReactNode }

/** Compatibility shim: the portal shell owns the top bar, pages no longer render a header. */
export const Header: (props: HeaderProps) => null = () => null

/** Compatibility shim: connection state is reported by the live hooks and shown by the shell. */
export const LivePill: (props: { state: LiveState; mode: string }) => null = () => null
