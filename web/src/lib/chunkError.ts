const CHUNK =
  /dynamically imported module|importing a module script|ChunkLoadError|Loading chunk|Loading CSS chunk/i

/** True when an error is a failed dynamic import, usually a build replaced while the tab stayed open. */
export const isChunkError = (error: unknown): boolean =>
  error instanceof Error && (CHUNK.test(error.message) || error.name === 'ChunkLoadError')
