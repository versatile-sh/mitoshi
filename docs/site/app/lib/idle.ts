/** Runs something in the next free moment of the browser, or a fifth of a second later where the browser does not tell; the answer calls it off. */
export function whenIdle(run: () => void): () => void {
  if (typeof window.requestIdleCallback !== 'function') {
    const id = window.setTimeout(run, 200);
    return () => window.clearTimeout(id);
  }
  const id = window.requestIdleCallback(run);
  return () => window.cancelIdleCallback(id);
}
