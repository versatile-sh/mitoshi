import type { Problem } from '../../lib/problem'
import type { Failure, AssistantState } from './chat'
import { toolErrorCodes, type StopReason, type ToolErrorCode, type TurnErrorCode } from './protocol'

export type ErrorCopy = { title: string; detail: string; fix?: { label: string; href: string } }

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
    title: 'The answer took too long',
    detail: 'It passed the time limit. Ask something narrower, or try again.',
  },
  policy: {
    title: 'Your organization does not allow this',
    detail: 'The settings of your organization do not let the assistant answer this question.',
  },
  internal: {
    title: 'Something failed on the server',
    detail: 'The answer ended with an error. Try again, and report it if it keeps happening.',
  },
} as const satisfies Record<TurnErrorCode, ErrorCopy>

export const toolErrorCopy = {
  not_found: 'It found nothing, or you may not see it.',
  invalid_input: 'The model asked for it in a way that Mitoshi does not understand.',
  tool_error: 'This step failed.',
  limit: 'The assistant reached its limit of steps for one answer.',
} as const satisfies Record<ToolErrorCode, string>

export const stopCopy = {
  end_turn: null,
  max_tokens: 'The answer reached the length limit and stops here.',
  refusal: 'The model declined to answer this.',
  tool_limit: 'The assistant reached its limit of steps, so this answer may be incomplete.',
} as const satisfies Record<StopReason, string | null>

export const toolErrorText = (code: string): string => {
  const known = toolErrorCodes.find((c) => c === code)
  return toolErrorCopy[known ?? 'tool_error']
}

const httpCopy = (p: Problem): ErrorCopy => {
  switch (p.status) {
    case 401:
      return {
        title: 'You are signed out',
        detail: 'Sign in again to ask the assistant.',
        fix: { label: 'Sign in', href: '/login' },
      }
    case 403:
      return {
        title: 'Your GitHub account is not linked',
        detail: 'The assistant reads only what you may read on GitHub, so it needs your account first.',
        fix: { label: 'Link GitHub account', href: '/auth/link' },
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
        detail: 'The server could not start the answer. Try again in a moment.',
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
