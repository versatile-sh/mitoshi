const PROJECT = 'https://github.com/versatile-sh/mitoshi/blob/main/'

/** The address of a file of the project at its newest state, such as `docs/CONFIG.md#tests`. */
export const projectFile = (path: string): string => `${PROJECT}${path}`
