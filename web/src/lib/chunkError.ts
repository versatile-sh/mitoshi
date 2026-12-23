const CHUNK =
  /dynamically imported module|importing a module script|ChunkLoadError|Loading chunk|Loading CSS chunk|Unable to preload CSS/i

/** True when an error is a failed dynamic import, of its script or its styles: a connection that dropped, or a build replaced while the tab stayed open. */
export const isChunkError = (error: unknown): boolean =>
  error instanceof Error && (CHUNK.test(error.message) || error.name === 'ChunkLoadError')
