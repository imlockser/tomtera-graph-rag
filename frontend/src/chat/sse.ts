import { createParser } from 'eventsource-parser'
import { ApiError, api, apiFetch } from './api'
import { parseEvent, type AgentEvent, type TerminalEvent } from './events'

// The server sends a heartbeat every 15 seconds.
const idleTimeoutMs = 35_000
const reconnectDelays = [500, 1000, 2000, 4000, 8000]

function delay(ms: number, signal: AbortSignal) {
  signal.throwIfAborted()
  return new Promise<void>((resolve, reject) => {
    function abort() {
      clearTimeout(timer)
      reject(signal.reason)
    }
    const timer = setTimeout(() => {
      signal.removeEventListener('abort', abort)
      resolve()
    }, ms)
    signal.addEventListener('abort', abort, { once: true })
  })
}

export async function readEvents(
  path: string,
  cursor: { cursor: number },
  signal: AbortSignal,
  onEvent: (event: AgentEvent, id: number) => void,
): Promise<TerminalEvent> {
  const idle = new AbortController()
  const streamSignal = AbortSignal.any([signal, idle.signal])
  let timer: ReturnType<typeof setTimeout> | undefined
  function resetIdleTimer() {
    clearTimeout(timer)
    timer = setTimeout(
      () => idle.abort(new DOMException('The event stream went silent.', 'TimeoutError')),
      idleTimeoutMs,
    )
  }

  let reader: ReadableStreamDefaultReader<Uint8Array> | undefined
  resetIdleTimer()
  try {
    const response = await apiFetch(path, {
      signal: streamSignal,
      headers: {
        Accept: 'text/event-stream',
        ...(cursor.cursor && { 'Last-Event-ID': String(cursor.cursor) }),
      },
    })
    if (
      !response.body ||
      response.headers.get('Content-Type')?.split(';')[0] !== 'text/event-stream'
    ) {
      await response.body?.cancel()
      throw new Error('The server did not return an event stream.')
    }

    reader = response.body.getReader()
    const decoder = new TextDecoder()
    let terminal: TerminalEvent | undefined
    const parser = createParser({
      onEvent(frame) {
        if (terminal || streamSignal.aborted) return
        const id = frame.id === undefined ? undefined : Number(frame.id)
        if (id !== undefined) {
          if (!Number.isSafeInteger(id) || id < 1) throw new Error('Invalid stream cursor.')
          if (id <= cursor.cursor) return
          if (id !== cursor.cursor + 1) throw new Error('A stream event was skipped.')
        }
        const event = parseEvent(frame.event, frame.data)
        if (event && 'attempt_id' in event) {
          if (id === undefined) throw new Error('Agent event has no cursor.')
          onEvent(event, id)
        } else if (event) {
          if (id !== undefined) throw new Error('Terminal event has a cursor.')
          terminal = event
        }
        if (id !== undefined) cursor.cursor = id
      },
    })

    while (!terminal) {
      const { value, done } = await reader.read()
      streamSignal.throwIfAborted()
      if (done) break
      resetIdleTimer()
      parser.feed(decoder.decode(value, { stream: true }))
    }
    if (terminal) return terminal
    throw new Error('The connection closed before the run finished.')
  } finally {
    clearTimeout(timer)
    if (reader) {
      await reader.cancel().catch(() => {})
      reader.releaseLock()
    }
  }
}

export async function streamRun(
  conversationId: string,
  runId: string,
  cursor: { cursor: number },
  signal: AbortSignal,
  onEvent: (event: AgentEvent, id: number) => void,
  onReconnect: (reconnecting: boolean) => void,
) {
  for (let attempt = 0; ; attempt++) {
    signal.throwIfAborted()
    try {
      return await readEvents(api.events(conversationId, runId), cursor, signal, (event, id) => {
        onReconnect(false)
        onEvent(event, id)
      })
    } catch (error) {
      const wait = reconnectDelays[attempt]
      if (signal.aborted || wait === undefined || (error instanceof ApiError && !error.retryable))
        throw error
      onReconnect(true)
      await delay(wait, signal)
    }
  }
}
