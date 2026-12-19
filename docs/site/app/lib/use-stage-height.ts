import { useEffect, useRef } from 'react';

/** Pins a stage to the height of its active panel after mount and follows it, so panel swaps animate through the CSS height transition; a disabled stage keeps its natural height. */
export function useStageHeight<T extends HTMLElement>(active: string, enabled = true) {
  const ref = useRef<T>(null);
  useEffect(() => {
    const stage = ref.current;
    if (!stage) return;
    const clear = () => {
      stage.style.removeProperty('block-size');
      delete stage.dataset.sized;
    };
    const panel = stage.querySelector<HTMLElement>(':scope > [data-active]');
    if (!enabled || !panel) {
      clear();
      return;
    }
    const fit = () => {
      stage.style.blockSize = `${panel.offsetHeight}px`;
    };
    fit();
    const frame = requestAnimationFrame(() => {
      stage.dataset.sized = '';
    });
    const observer = new ResizeObserver(fit);
    observer.observe(panel);
    return () => {
      cancelAnimationFrame(frame);
      observer.disconnect();
    };
  }, [active, enabled]);
  return ref;
}
