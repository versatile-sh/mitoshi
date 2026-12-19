import { isRecord } from '../../lib/record'
import { isNotFound } from '../../lib/problem'

/** True when the server has no token endpoints: a 404, or a page that is not JSON. */
export const unavailable = (error: unknown): boolean =>
  isNotFound(error) || (isRecord(error) && error['status'] === 'PARSING_ERROR')
