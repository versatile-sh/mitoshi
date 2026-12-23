import { isValidElement, type ReactNode } from 'react'

const said = (node: ReactNode): string => {
  if (typeof node === 'string' || typeof node === 'number') return String(node)
  if (Array.isArray(node)) return node.map(said).join('')
  if (isValidElement<{ children?: ReactNode }>(node)) return ` ${said(node.props.children)} `
  return ''
}

/** The words of a small piece of interface as one line, for a place that holds only text. */
export const textOf = (node: ReactNode): string => said(node).replace(/\s+/g, ' ').trim()
