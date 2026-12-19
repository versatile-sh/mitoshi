import type { Problem } from '../../lib/problem'
import type { Failure, AssistantState } from './chat'
import { toolErrorCodes, type StopReason, type ToolErrorCode, type TurnErrorCode } from './protocol'

export type ErrorCopy = { title: string; detail: string }

export const turnErrorCopy = {
  budget_exceeded: {
    title: 'The daily budget is used up',
    detail: 'Ask again tomorrow, or ask an administrator to raise the budget of the assistant.',
  },
  provider_unavailable: {
    title: 'The model provider did not answer',
    detail: 'The provider could not be reached. Try again in a moment.',
  },
  interrupted: {
    title: 'The answer was cut off',
    detail: 'The connection ended before the answer was complete. You can ask again.',
  },
  timeout: {
    title: 'The turn took too long',
    detail: 'It passed the time limit of one turn. Ask a narrower question, or try again.',
  },
  policy: {
    title: 'Your organization does not allow this',
    detail: 'The settings of your organization do not let the assistant answer this question.',
  },
  internal: {
    title: 'Something failed on the server',
    detail: 'The turn ended with an error. Try again, and report it if it keeps happening.',
  },
} as const satisfies Record<TurnErrorCode, ErrorCopy>

export const toolErrorCopy = {
  not_found: 'The tool found nothing, or you cannot see it.',
  invalid_input: 'The tool refused the input the model gave it.',
  tool_error: 'The tool failed.',
  limit: 'The assistant reached its limit of tool calls for this turn.',
} as const satisfies Record<ToolErrorCode, string>

export const stopCopy = {
  end_turn: null,
  max_tokens: 'The answer reached the length limit and stops here.',
  refusal: 'The model declined to answer this.',
  tool_limit: 'The assistant reached its limit of tool calls, so this answer may be incomplete.',
} as const satisfies Record<StopReason, string | null>

export const toolErrorText = (code: string): string => {
  const known = toolErrorCodes.find((c) => c === code)
  return toolErrorCopy[known ?? 'tool_error']
}

const httpCopy = (p: Problem): ErrorCopy => {
  switch (p.status) {
    case 401:
      return { title: 'You are signed out', detail: 'Sign in again to ask the assistant.' }
    case 403:
      return {
        title: 'Link your GitHub account',
        detail: 'The assistant reads with your own GitHub access, so link your account first.',
      }
    case 404:
      return {
        title: 'The assistant is not available here',
        detail:
          'Your organization has not turned it on, you may not use it, or the repository is not visible to you.',
      }
    case 429:
      return {
        title: 'Too many questions at once',
        detail: p.retryAfterS
          ? `Wait ${p.retryAfterS} seconds, then ask again.`
          : 'Wait a moment, then ask again.',
      }
    case 503:
      return {
        title: 'The assistant is unavailable',
        detail: 'The server could not start the turn. Try again in a moment.',
      }
    default:
      return { title: p.title, detail: p.detail }
  }
}

/** The title and the next step for a failed answer, whichever way it failed. */
export const failureCopy = (failure: Failure): ErrorCopy => {
  switch (failure.kind) {
    case 'turn':
      return turnErrorCopy[failure.code]
    case 'network':
      return {
        title: 'Cannot reach the server',
        detail: 'The question got no answer. Check your connection and ask again.',
      }
    default:
      return httpCopy(failure.problem)
  }
}

/** The line under a finished answer that was not a plain stop, or null. */
export const endNote = (state: AssistantState, stop: StopReason | null): string | null =>
  state === 'stopped' ? 'You stopped this answer.' : state === 'done' && stop !== null ? stopCopy[stop] : null
