import { useEffect } from 'react'
import { watchBlocks } from './blocks'
import { Carry } from './Carry'

const content = (): HTMLElement | null => document.getElementById('content')

/** The movement of whole pages, mounted once beside the page: a change of address inside a page fades over what it swaps, and blocks glide when one above them grows or shrinks. */
export const PageMotion = ({ address }: { address: string }) => {
  useEffect(function glideBlocks() {
    const box = content()
    return box ? watchBlocks(box) : undefined
  }, [])
  return <Carry on={address} region={content} />
}
