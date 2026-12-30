import type { ReactNode } from 'react';
import { whenIdle } from '@/lib/idle';

function drawTheRest(main: HTMLElement | null) {
  if (!main || !('later' in main.dataset)) return;
  const parts = [...main.children].filter((part) => part instanceof HTMLElement);
  let cancel = () => {};
  const draw = () => {
    const part = parts.shift();
    if (!part) return;
    part.style.contentVisibility = 'visible';
    cancel = whenIdle(draw);
  };
  cancel = whenIdle(draw);
  return () => cancel();
}

/** The main part of a long page. The page of the server draws what stands far below the window only when the reader comes near or the browser is idle; a page that a link of the site opened is whole at once. */
export function DrawLater({ children }: { children: ReactNode }) {
  return (
    <main id="main" ref={drawTheRest} data-later={import.meta.env.SSR ? '' : undefined} suppressHydrationWarning>
      {children}
    </main>
  );
}
