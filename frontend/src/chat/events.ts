import type { Turn, Usage } from './api'

type Attempt = {
  round: number
  attempt_id: string
}

type ToolInvocation = {
  name: string
  call_id: string
  arguments: Record<string, unknown>
}

export type Tool = ToolInvocation & {
  result: string
  artifact_ref: string | null
  is_error: boolean
}

export type AgentEvent = Attempt &
  (
    | { kind: 'round_started' | 'thinking_done' }
    | { kind: 'round_resolved'; has_tool_calls: boolean }
    | ({ kind: 'tool_started' } & ToolInvocation)
    | { kind: 'thinking' | 'answer'; text: string }
    | ({ kind: 'tool_call' } & Tool)
    | {
        kind: 'failed'
        message: string
        rounds: number
        usage: Usage | null
        usage_complete: boolean
      }
  )

export type RunCompletion = Omit<Turn['data'], 'kind'>

export type TerminalEvent = Turn['data'] | { kind: 'run_failed' | 'cancelled'; run_id: string }

export type Block = { id: string; attempt?: Attempt } & (
  | {
      type: 'answer'
      text: string
    }
  | {
      type: 'thinking'
      text: string
      completed: boolean
    }
  | {
      type: 'notice'
      text: string
      error: boolean
    }
  | ({
      type: 'tool'
      result: string | null
      artifact_ref: string | null
      is_error: boolean | null
    } & ToolInvocation)
)

export interface StreamContent {
  blocks: Block[]
  attempts: Record<number, string>
  failure: string
}

export type ChatTurn = {
  id: string
  number: number
  query: string | null
  blocks: Block[]
  completion?: RunCompletion
}

export function record(value: unknown): Record<string, unknown> | undefined {
  return value && typeof value === 'object' && !Array.isArray(value)
    ? (value as Record<string, unknown>)
    : undefined
}

export function isArtifactRef(value: unknown): value is string {
  return typeof value === 'string' && /^r[1-9][0-9]*_a[1-9][0-9]*$/.test(value)
}

export function isUsage(value: unknown): value is Usage | null {
  if (value === null) return true

  const data = record(value)

  return (
    !!data &&
    typeof data.input_tokens === 'number' &&
    typeof data.output_tokens === 'number' &&
    typeof data.total_tokens === 'number' &&
    (data.cached_tokens === null || typeof data.cached_tokens === 'number')
  )
}

export function isRunCompletion(
  data: Record<string, unknown>,
): data is Record<string, unknown> & RunCompletion {
  return (
    isUsage(data.usage) &&
    typeof data.rounds === 'number' &&
    Number.isSafeInteger(data.rounds) &&
    data.rounds > 0 &&
    typeof data.duration_sec === 'number' &&
    Number.isFinite(data.duration_sec) &&
    data.duration_sec >= 0
  )
}

export function parseEvent(
  name: string | undefined,
  json: string,
): AgentEvent | TerminalEvent | undefined {
  const data = record(JSON.parse(json))

  if (!data) throw new Error('Invalid event payload')

  if (name === 'done' && isRunCompletion(data)) {
    const { usage, rounds, duration_sec } = data
    return { kind: name, usage, rounds, duration_sec }
  }

  if ((name === 'cancelled' || name === 'run_failed') && typeof data.run_id === 'string') {
    return { kind: name, run_id: data.run_id }
  }

  if (
    name &&
    [
      'round_started',
      'thinking',
      'thinking_done',
      'answer',
      'round_resolved',
      'tool_started',
      'tool_call',
      'failed',
    ].includes(name)
  ) {
    if (
      data.kind !== name ||
      typeof data.round !== 'number' ||
      typeof data.attempt_id !== 'string'
    ) {
      throw new Error('Invalid agent event')
    }

    const attempt = {
      round: data.round,
      attempt_id: data.attempt_id,
    }

    if (name === 'round_started' || name === 'thinking_done') {
      return { kind: name, ...attempt }
    }

    if (name === 'round_resolved' && typeof data.has_tool_calls === 'boolean') {
      return {
        kind: name,
        ...attempt,
        has_tool_calls: data.has_tool_calls,
      }
    }

    if ((name === 'answer' || name === 'thinking') && typeof data.text === 'string') {
      return {
        kind: name,
        ...attempt,
        text: data.text,
      }
    }

    const args = record(data.arguments)

    if (
      (name === 'tool_started' || name === 'tool_call') &&
      typeof data.name === 'string' &&
      typeof data.call_id === 'string' &&
      args
    ) {
      const tool = {
        ...attempt,
        name: data.name,
        call_id: data.call_id,
        arguments: args,
      }

      if (name === 'tool_started') {
        return { kind: name, ...tool }
      }

      if (
        typeof data.result === 'string' &&
        (data.artifact_ref === null || isArtifactRef(data.artifact_ref)) &&
        typeof data.is_error === 'boolean' &&
        (!data.is_error || data.artifact_ref === null)
      ) {
        return {
          kind: name,
          ...tool,
          result: data.result,
          artifact_ref: data.artifact_ref,
          is_error: data.is_error,
        }
      }
    }

    if (
      name === 'failed' &&
      typeof data.message === 'string' &&
      typeof data.rounds === 'number' &&
      isUsage(data.usage) &&
      typeof data.usage_complete === 'boolean'
    ) {
      return {
        kind: name,
        ...attempt,
        message: data.message,
        rounds: data.rounds,
        usage: data.usage,
        usage_complete: data.usage_complete,
      }
    }

    throw new Error('Invalid agent event')
  }

  if (name === 'done' || name === 'cancelled' || name === 'run_failed') {
    throw new Error('Invalid terminal event')
  }
}

export function applyEvent(target: StreamContent, event: AgentEvent, id: number) {
  const { round, attempt_id } = event
  const attempt = { round, attempt_id }

  const sameAttempt = (block: Block) =>
    block.attempt?.round === round && block.attempt.attempt_id === attempt_id

  if (event.kind === 'round_started') {
    if (target.attempts[round] && target.attempts[round] !== attempt_id) {
      target.blocks = target.blocks.filter((block) => (block.attempt?.round ?? 0) < round)

      for (const key of Object.keys(target.attempts).map(Number)) {
        if (key >= round) delete target.attempts[key]
      }

      target.failure = ''
    }

    target.attempts[round] = attempt_id
    return
  }

  if (target.attempts[round] !== attempt_id) return

  if (event.kind === 'failed') {
    target.failure = event.message
    return
  }

  if (event.kind === 'thinking_done') {
    for (const block of target.blocks) {
      if (block.type === 'thinking' && sameAttempt(block)) {
        block.completed = true
      }
    }

    return
  }

  if (event.kind === 'tool_started') {
    const existing = target.blocks.find(
      (block) => block.type === 'tool' && sameAttempt(block) && block.call_id === event.call_id,
    )

    if (existing) return

    target.blocks.push({
      type: 'tool',
      id: String(id),
      attempt,
      name: event.name,
      call_id: event.call_id,
      arguments: event.arguments,
      result: null,
      artifact_ref: null,
      is_error: null,
    })

    return
  }

  if (event.kind === 'tool_call') {
    const existing = target.blocks.find(
      (block) => block.type === 'tool' && sameAttempt(block) && block.call_id === event.call_id,
    )

    if (existing?.type !== 'tool') {
      throw new Error(`Received tool_call without tool_started: ${event.call_id}`)
    }

    existing.result = event.result
    existing.artifact_ref = event.artifact_ref
    existing.is_error = event.is_error
    return existing
  }

  const last = target.blocks.at(-1)

  if (event.kind === 'thinking') {
    if (last?.type === 'thinking' && sameAttempt(last) && !last.completed) {
      last.text += event.text
    } else {
      target.blocks.push({
        type: 'thinking',
        id: String(id),
        attempt,
        text: event.text,
        completed: false,
      })
    }

    return
  }

  if (event.kind === 'answer') {
    if (last?.type === 'answer' && sameAttempt(last)) {
      last.text += event.text
    } else {
      target.blocks.push({
        type: 'answer',
        id: String(id),
        attempt,
        text: event.text,
      })
    }
  }
}
