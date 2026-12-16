import { isArtifactRef, isRunCompletion, record } from './events'

export interface Conversation {
  id: string
  title: string
  created_at: string
  updated_at: string
}

export interface Usage {
  input_tokens: number
  output_tokens: number
  total_tokens: number
  cached_tokens: number | null
}

export interface Run {
  run_id: string
  run_number: number
  query: string
  cancel_requested: boolean
}

export interface Turn {
  id: string
  run_number: number
  created_at: string
  data: {
    kind: 'done'
    usage: Usage | null
    rounds: number
    duration_sec: number
  }
}

export interface Artifact {
  kind: 'table' | 'chart' | 'document' | 'unknown'
  data: Record<string, unknown>
  path: string | null
}

export interface ConversationDetail extends Conversation {
  turns: Turn[]
  active_run: Run | null
  artifacts: Record<string, Artifact>
}

export interface StartRequest {
  request_id: string
  query: string
}

export interface StartResponse {
  conversation_id: string
  run_id: string
  run_number: number
  active: boolean
  cancel_requested: boolean
  title?: string
}

export type CancelResponse = {
  run_id: string
}

function isConversation(value: unknown): value is Conversation {
  const data = record(value)
  return (
    !!data &&
    typeof data.id === 'string' &&
    data.id.length > 0 &&
    typeof data.title === 'string' &&
    typeof data.created_at === 'string' &&
    typeof data.updated_at === 'string'
  )
}

function positiveInteger(value: unknown): value is number {
  return typeof value === 'number' && Number.isSafeInteger(value) && value > 0
}

function isTurn(value: unknown): value is Turn {
  const turn = record(value)
  const data = record(turn?.data)
  return (
    !!turn &&
    typeof turn.id === 'string' &&
    turn.id.length > 0 &&
    positiveInteger(turn.run_number) &&
    typeof turn.created_at === 'string' &&
    !!data &&
    data.kind === 'done' &&
    isRunCompletion(data)
  )
}

function isRun(value: unknown): value is Run {
  const data = record(value)
  return (
    !!data &&
    typeof data.run_id === 'string' &&
    data.run_id.length > 0 &&
    positiveInteger(data.run_number) &&
    typeof data.query === 'string' &&
    typeof data.cancel_requested === 'boolean'
  )
}

function isArtifact(value: unknown): value is Artifact {
  const artifact = record(value)
  return (
    !!artifact &&
    (artifact.kind === 'table' ||
      artifact.kind === 'chart' ||
      artifact.kind === 'document' ||
      artifact.kind === 'unknown') &&
    !!record(artifact.data) &&
    (artifact.path === null || typeof artifact.path === 'string')
  )
}

function isArtifacts(value: unknown): value is Record<string, Artifact> {
  const artifacts = record(value)
  return (
    !!artifacts &&
    Object.entries(artifacts).every(([ref, artifact]) => isArtifactRef(ref) && isArtifact(artifact))
  )
}

function isConversationDetail(value: unknown): value is ConversationDetail {
  const data = record(value)
  return (
    !!data &&
    isConversation(value) &&
    Array.isArray(data.turns) &&
    data.turns.every(isTurn) &&
    (data.active_run === null || isRun(data.active_run)) &&
    isArtifacts(data.artifacts)
  )
}

function isStartResponse(value: unknown): value is StartResponse {
  const data = record(value)
  return (
    !!data &&
    typeof data.conversation_id === 'string' &&
    data.conversation_id.length > 0 &&
    typeof data.run_id === 'string' &&
    data.run_id.length > 0 &&
    positiveInteger(data.run_number) &&
    typeof data.active === 'boolean' &&
    typeof data.cancel_requested === 'boolean' &&
    (data.title === undefined || typeof data.title === 'string')
  )
}

function isCancelResponse(value: unknown): value is CancelResponse {
  const data = record(value)
  return !!data && typeof data.run_id === 'string' && data.run_id.length > 0
}

const httpTimeoutMs = 15_000
const apiBaseUrl = import.meta.env.VITE_API_BASE_URL
if (apiBaseUrl === undefined) {
  throw new Error('Set VITE_API_BASE_URL in frontend/.env.local.')
}
const base = apiBaseUrl.replace(/\/+$/, '')
const conversations = '/conversations'
const conversation = (id: string) => `${conversations}/${encodeURIComponent(id)}`
const run = (id: string, runId: string) => `${conversation(id)}/runs/${encodeURIComponent(runId)}`

export class ApiError extends Error {
  constructor(
    public readonly status: number,
    message: string,
  ) {
    super(message)
  }

  get retryable() {
    return this.status >= 500 || this.status === 408 || this.status === 429
  }
}

export class RequestTimeoutError extends Error {
  constructor() {
    super('The request timed out.')
  }
}

export class ResponseFormatError extends Error {
  constructor() {
    super('The server returned a response in an unexpected format.')
  }
}

export async function apiFetch(path: string, init?: RequestInit) {
  const response = await fetch(base + path, init)
  if (response.ok) return response
  const body: unknown = await response.json().catch(() => null)
  const error =
    body && typeof body === 'object' && 'error' in body && typeof body.error === 'string'
      ? body.error
      : `Request failed (${response.status})`
  throw new ApiError(response.status, error)
}

async function request<T>(
  path: string,
  init: RequestInit,
  decode: (response: Response) => T | Promise<T>,
): Promise<T> {
  const timeout = new AbortController()
  const signal = init.signal ? AbortSignal.any([init.signal, timeout.signal]) : timeout.signal
  const timer = setTimeout(() => timeout.abort(new RequestTimeoutError()), httpTimeoutMs)
  try {
    signal.throwIfAborted()
    const result = await decode(await apiFetch(path, { ...init, signal }))
    signal.throwIfAborted()
    return result
  } catch (error) {
    signal.throwIfAborted()
    throw error
  } finally {
    clearTimeout(timer)
  }
}

function json<T>(
  path: string,
  accepts: (value: unknown) => value is T,
  init: RequestInit = {},
): Promise<T> {
  return request(path, init, async (response) => {
    const value: unknown = await response.json().catch((error: unknown) => {
      if (error instanceof SyntaxError) throw new ResponseFormatError()
      throw error
    })
    if (!accepts(value)) throw new ResponseFormatError()
    return value
  })
}

function writeJson(method: 'POST' | 'PATCH', body: object): RequestInit {
  return { method, headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body) }
}

export const api = {
  documentUrl: (id: string) => `${base}/api/documents/${encodeURIComponent(id)}`,
  list: () =>
    json(
      conversations,
      (value): value is Conversation[] => Array.isArray(value) && value.every(isConversation),
    ),
  get: (id: string, signal?: AbortSignal) =>
    json(conversation(id), isConversationDetail, { signal }),
  getArtifact: (id: string, ref: string, signal?: AbortSignal) =>
    json(`${conversation(id)}/artifacts/${encodeURIComponent(ref)}`, isArtifact, { signal }),
  getActiveRun: (id: string, signal?: AbortSignal) =>
    json(
      `${conversation(id)}/active-run`,
      (value): value is { active_run: Run | null } => {
        const data = record(value)
        return !!data && (data.active_run === null || isRun(data.active_run))
      },
      { signal },
    ),
  start: (id: string | null, request: StartRequest) =>
    json(
      id ? `${conversation(id)}/runs` : conversations,
      (value): value is StartResponse =>
        isStartResponse(value) &&
        value.run_id === request.request_id &&
        value.conversation_id === (id ?? request.request_id).toLowerCase(),
      writeJson('POST', request),
    ),
  rename: (id: string, title: string) =>
    json(conversation(id), isConversation, writeJson('PATCH', { title })),
  remove: (id: string) =>
    request(conversation(id), { method: 'DELETE' }, (response) => {
      if (response.status !== 204) throw new ResponseFormatError()
    }),
  cancel: (id: string, runId: string) =>
    json(
      `${run(id, runId)}/cancel`,
      (value): value is CancelResponse => isCancelResponse(value) && value.run_id === runId,
      { method: 'POST' },
    ),
  events: (id: string, runId: string) => `${run(id, runId)}/events`,
}
