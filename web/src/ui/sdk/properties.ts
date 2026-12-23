const PLAIN = ['--available-height', '--available-width']

const NUMBERS = ['--drawer-progress', '--drawer-dim', '--drawer-expand', '--drawer-stack']

const register = (property: PropertyDefinition): void => {
  try {
    CSS.registerProperty(property)
  } catch {
    return
  }
}

/** Registers what the overlays of the SDK register at their first use, while the page is still empty: a registration styles every element of the page again. */
export const registerOverlayProperties = (): void => {
  for (const name of PLAIN) register({ name, syntax: '*', inherits: false })
  for (const name of NUMBERS) register({ name, syntax: '<number>', inherits: false, initialValue: '0' })
}
