import { useEffect, useEffectEvent, useRef, useState, type RefObject } from 'react'
import { prefersReducedMotion } from '../../lib/motion'

export type FullPhase = 'off' | 'on' | 'leaving'

export const LEAVE_MS = 220
const CHORD_MS = 1200

const typing = (t: EventTarget | null): boolean =>
  t instanceof HTMLElement && (t.isContentEditable || ['INPUT', 'TEXTAREA', 'SELECT'].includes(t.tagName))

const inertAround = (stage: HTMLElement): (() => void) => {
  const page = stage.closest('main') ?? document.body
  const frozen: Element[] = []
  for (let node: HTMLElement | null = stage; node && node !== page; node = node.parentElement) {
    for (const sib of node.parentElement?.children ?? []) {
      if (sib === node || sib.hasAttribute('inert')) continue
      sib.setAttribute('inert', '')
      frozen.push(sib)
    }
  }
  return () => {
    for (const el of frozen) el.removeAttribute('inert')
  }
}

export const useFullscreen = (enabled: boolean, stage: RefObject<HTMLElement | null>) => {
  const [phase, setPhase] = useState<FullPhase>('off')
  const chord = useRef(0)
  const active = enabled && phase !== 'off'

  const enter = () => setPhase((p) => (p === 'off' ? 'on' : p))
  const leave = () => setPhase((p) => (p === 'on' ? (prefersReducedMotion() ? 'off' : 'leaving') : p))
  const toggle = () =>
    setPhase((p) => (p === 'on' ? (prefersReducedMotion() ? 'off' : 'leaving') : p === 'off' ? 'on' : p))

  const onKey = useEffectEvent((e: KeyboardEvent) => {
    if (e.metaKey || e.ctrlKey || e.altKey || typing(e.target)) return
    if (e.key === 'Escape') {
      if (phase === 'on' && !document.querySelector('dialog[open]')) {
        e.preventDefault()
        leave()
      }
      return
    }
    if (e.key === 'g') {
      chord.current = e.timeStamp
      return
    }
    const chorded = e.timeStamp - chord.current < CHORD_MS
    chord.current = 0
    if (e.key !== 'f' || !enabled || chorded || document.querySelector('dialog[open]')) return
    e.preventDefault()
    toggle()
  })

  useEffect(() => {
    addEventListener('keydown', onKey)
    return () => removeEventListener('keydown', onKey)
  }, [])

  useEffect(() => {
    if (phase !== 'leaving') return undefined
    const id = setTimeout(() => setPhase('off'), LEAVE_MS)
    return () => clearTimeout(id)
  }, [phase])

  useEffect(() => {
    const root = stage.current
    if (!active || !root) return undefined
    document.getElementById('content')?.scrollTo({ top: 0 })
    return inertAround(root)
  }, [active, stage])

  return { phase: enabled ? phase : ('off' as FullPhase), enter, leave, toggle }
}
