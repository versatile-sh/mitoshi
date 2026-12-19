import type { ReactNode } from 'react'
import { RouteLink } from './RouteLink'

type CardBase = { className?: string; children: ReactNode }

export type CardProps = CardBase &
  (
    | { as?: 'div' | 'article'; 'aria-label'?: string }
    | { as: 'button'; onClick: () => void; 'aria-haspopup'?: 'dialog' | 'menu'; 'aria-label'?: string }
    | { as: 'link'; to: string; 'aria-label'?: string }
  )

/** The card chrome of a `Cell` as one block you can act on: `as="button"` runs `onClick`, `as="link"` goes to `to`, the rest is a plain container; hover and focus are drawn the same for all. */
export const Card = (props: CardProps) => {
  const className = [
    'card',
    props.as === 'button' || props.as === 'link' ? 'is-action' : '',
    props.className ?? '',
  ]
    .filter(Boolean)
    .join(' ')
  if (props.as === 'button')
    return (
      <button
        type="button"
        className={className}
        aria-haspopup={props['aria-haspopup']}
        aria-label={props['aria-label']}
        onClick={props.onClick}
      >
        {props.children}
      </button>
    )
  if (props.as === 'link')
    return (
      <RouteLink className={className} to={props.to} aria-label={props['aria-label']}>
        {props.children}
      </RouteLink>
    )
  const Tag = props.as ?? 'div'
  return (
    <Tag className={className} aria-label={props['aria-label']}>
      {props.children}
    </Tag>
  )
}
