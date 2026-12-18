import { useEffect } from 'react';

const NAVIGATION_KEYS = new Set(['Tab', 'ArrowUp', 'ArrowDown', 'ArrowLeft', 'ArrowRight', 'Home', 'End', 'PageUp', 'PageDown']);

/** Records on html[data-input] whether the visitor uses a pointer or the keyboard, so only the keyboard draws a focus outline. */
export function InputModality() {
  useEffect(() => {
    const root = document.documentElement;
    const pointer = () => {
      root.dataset.input = 'pointer';
    };
    const keyboard = (event: KeyboardEvent) => {
      if (NAVIGATION_KEYS.has(event.key)) root.dataset.input = 'keyboard';
    };
    document.addEventListener('pointerdown', pointer, true);
    document.addEventListener('keydown', keyboard, true);
    return () => {
      document.removeEventListener('pointerdown', pointer, true);
      document.removeEventListener('keydown', keyboard, true);
    };
  }, []);
  return null;
}
