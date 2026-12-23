import { useEffect, useRef, type ReactNode } from 'react';
import { whenIdle } from '@/lib/idle';

/** The main part of a long page. The page of the server draws what stands far below the window only when the reader comes near or the browser is idle; a page that a link of the site opened is whole at once. */
export function DrawLater({ children }: { children: ReactNode }) {
  const main = useRef<HTMLElement>(null);
  useEffect(function drawTheRest() {
    if (!main.current || !('later' in main.current.dataset)) return;
    const parts = [...main.current.children].filter((part) => part instanceof HTMLElement);
    let cancel = () => {};
    const draw = () => {
      const part = parts.shift();
      if (!part) return;
      part.style.contentVisibility = 'visible';
      cancel = whenIdle(draw);
    };
    cancel = whenIdle(draw);
    return () => cancel();
  }, []);
  return (
    <main id="main" ref={main} data-later={import.meta.env.SSR ? '' : undefined} suppressHydrationWarning>
      {children}
    </main>
  );
}
