import type { StartRequest } from './api'

// Finished runs expose their events but no longer expose the original query.
const prefix = (conversationId: string) => `agent-chat:prompt:${conversationId}:`

export function rememberPrompt(conversationId: string, runId: string, query: string) {
  try {
    localStorage.setItem(prefix(conversationId) + runId, query)
  } catch {
    // The active transcript remains usable when browser storage is disabled.
  }
}

export function readPrompt(conversationId: string, runId: string) {
  try {
    return localStorage.getItem(prefix(conversationId) + runId)
  } catch {
    return null
  }
}

export function forgetPrompt(conversationId: string, runId: string) {
  try {
    localStorage.removeItem(prefix(conversationId) + runId)
  } catch {
    // Storage can be unavailable in private browsing contexts.
  }
}

export function forgetPrompts(conversationId: string) {
  try {
    for (const key of Object.keys(localStorage)) {
      if (key.startsWith(prefix(conversationId))) localStorage.removeItem(key)
    }
  } catch {
    // Storage can be unavailable in private browsing contexts.
  }
}

const key = (id: string | null) => `agent-chat:pending:${id ?? 'new'}`

export function readPending(id: string | null): StartRequest | null {
  try {
    const value = sessionStorage.getItem(key(id))
    if (value) {
      const request: unknown = JSON.parse(value)
      if (
        request &&
        typeof request === 'object' &&
        'request_id' in request &&
        typeof request.request_id === 'string' &&
        'query' in request &&
        typeof request.query === 'string'
      ) {
        return { request_id: request.request_id, query: request.query }
      }
    }
  } catch {
    // In-memory retries remain available if the browser blocks storage.
  }
  return null
}

export function savePending(id: string | null, request: StartRequest | null) {
  try {
    if (request) sessionStorage.setItem(key(id), JSON.stringify(request))
    else sessionStorage.removeItem(key(id))
  } catch {
    // In-memory retries remain available if the browser blocks storage.
  }
}
