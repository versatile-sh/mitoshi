import { useEffect, useRef } from 'react'

/** Keeps a native dialog's modal state in step with `open`. */
export const useModal = (open: boolean) => {
  const ref = useRef<HTMLDialogElement>(null)
  useEffect(
    function syncDialogModal() {
      const d = ref.current
      if (!d) return
      if (open && !d.open) d.showModal()
      if (!open && d.open) d.close()
    },
    [open],
  )
  return ref
}
