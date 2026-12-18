/** True for a non-null object, arrays included; the guard readers of untyped JSON narrow with. */
export const isRecord = (v: unknown): v is Record<string, unknown> => typeof v === 'object' && v !== null

/** True for a non-null object that is not an array. */
export const isPlainRecord = (v: unknown): v is Record<string, unknown> => isRecord(v) && !Array.isArray(v)
