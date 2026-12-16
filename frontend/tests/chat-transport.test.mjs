import assert from 'node:assert/strict'
import { after, test } from 'node:test'
import { fileURLToPath } from 'node:url'
import { createServer } from 'vite'

process.env.VITE_API_BASE_URL = 'http://backend.test'

const server = await createServer({
  root: fileURLToPath(new URL('../', import.meta.url)),
  configFile: false,
  optimizeDeps: { noDiscovery: true },
  server: { middlewareMode: true, ws: false, watch: null },
})
after(() => server.close())
const { ApiError, RequestTimeoutError, ResponseFormatError, api } =
  await server.ssrLoadModule('/src/chat/api.ts')
const { readEvents, streamRun } = await server.ssrLoadModule('/src/chat/sse.ts')

const timestamp = '2026-01-01T10:00:00Z'
const conversation = { id: 'a', title: 'Chat', created_at: timestamp, updated_at: timestamp }
const turn = {
  id: 'saved',
  created_at: timestamp,
  run_number: 1,
  data: { kind: 'done', usage: null, rounds: 1, duration_sec: 0 },
}

test('HTTP decoding accepts nullable and optional fields and handles 204 without JSON', async (t) => {
  const withActiveRun = {
    ...conversation,
    turns: [
      {
        ...turn,
        data: {
          ...turn.data,
          usage: {
            input_tokens: 3,
            output_tokens: 2,
            total_tokens: 5,
            cached_tokens: null,
          },
        },
      },
    ],
    artifacts: { r1_a1: { kind: 'table', data: {}, path: null } },
    active_run: { run_id: 'live', query: 'Question', run_number: 2, cancel_requested: true },
  }
  const start = {
    conversation_id: 'a',
    run_id: 'request',
    run_number: 1,
    active: true,
    cancel_requested: false,
  }
  const cancel = { run_id: 'live' }
  const replies = [
    Response.json([conversation]),
    Response.json({ ...conversation, turns: [turn], artifacts: {}, active_run: null }),
    Response.json(withActiveRun),
    Response.json(start, { status: 202 }),
    Response.json(conversation),
    Response.json(cancel, { status: 202 }),
    new Response(null, { status: 204 }),
  ]
  t.mock.method(globalThis, 'fetch', async () => replies.shift())
  assert.deepEqual(await api.list(), [conversation])
  assert.deepEqual(await api.get('a'), {
    ...conversation,
    turns: [turn],
    artifacts: {},
    active_run: null,
  })
  assert.deepEqual(await api.get('a'), withActiveRun)
  assert.deepEqual(await api.start('a', { request_id: 'request', query: 'Q' }), start)
  assert.deepEqual(await api.rename('a', 'Chat'), conversation)
  assert.deepEqual(await api.cancel('a', 'live'), cancel)
  assert.equal(await api.remove('a'), undefined)
})

test('HTTP decoding rejects malformed JSON, missing fields and invalid nested responses', async (t) => {
  const replies = [
    new Response('{'),
    Response.json([{}]),
    Response.json({ ...conversation, turns: [] }),
    Response.json({
      ...conversation,
      turns: [{ ...turn, data: { kind: 'done' } }],
      artifacts: {},
      active_run: null,
    }),
    Response.json({
      ...conversation,
      turns: [],
      artifacts: {},
      active_run: { run_id: 'live', cancel_requested: false },
    }),
    Response.json(
      { conversation_id: 'a', run_number: 1, active: true, cancel_requested: false },
      { status: 202 },
    ),
    Response.json({ id: 'a', title: 'Chat' }),
    Response.json({ run_id: 'other' }, { status: 202 }),
    Response.json({}),
  ]
  t.mock.method(globalThis, 'fetch', async () => replies.shift())
  await assert.rejects(api.list(), ResponseFormatError)
  await assert.rejects(api.list(), ResponseFormatError)
  for (let i = 0; i < 3; i++) await assert.rejects(api.get('a'), ResponseFormatError)
  await assert.rejects(api.start('a', { request_id: 'request', query: 'Q' }), ResponseFormatError)
  await assert.rejects(api.rename('a', 'Chat'), ResponseFormatError)
  await assert.rejects(api.cancel('a', 'live'), ResponseFormatError)
  await assert.rejects(api.remove('a'), ResponseFormatError)
})

test('HTTP timeout includes the body and differs from explicit abort, HTTP and network errors', async (t) => {
  t.mock.timers.enable({ apis: ['setTimeout'] })
  t.mock.method(
    globalThis,
    'fetch',
    async (_url, { signal }) =>
      new Response(
        new ReadableStream({
          start(controller) {
            signal.addEventListener('abort', () => controller.error(signal.reason), { once: true })
          },
        }),
      ),
  )
  const timedOut = assert.rejects(api.list(), RequestTimeoutError)
  await settle()
  t.mock.timers.tick(15_000)
  await timedOut

  const controller = new AbortController()
  const aborted = assert.rejects(api.get('a', controller.signal), { name: 'AbortError' })
  await settle()
  controller.abort()
  await aborted

  t.mock.method(globalThis, 'fetch', async () =>
    Response.json({ error: 'Conflict' }, { status: 409 }),
  )
  await assert.rejects(api.list(), (error) => error instanceof ApiError && error.status === 409)
  const networkError = new TypeError('Network unavailable')
  t.mock.method(globalThis, 'fetch', async () => {
    throw networkError
  })
  await assert.rejects(api.list(), (error) => error === networkError)
})

function settle() {
  return new Promise((resolve) => setImmediate(resolve))
}

function mockStreams(t) {
  const streams = []
  t.mock.method(globalThis, 'fetch', async (_url, { signal, headers }) => {
    const stream = { signal, headers, cancelled: false }
    const body = new ReadableStream({
      start(controller) {
        stream.controller = controller
        signal.addEventListener('abort', () => controller.error(signal.reason), { once: true })
      },
      cancel() {
        stream.cancelled = true
      },
    })
    streams.push(stream)
    return new Response(body, { headers: { 'Content-Type': 'text/event-stream' } })
  })
  return streams
}

const bytes = new TextEncoder()
const answer = (id, text) =>
  `id: ${id}\nevent: answer\ndata: ${JSON.stringify({ kind: 'answer', round: 1, attempt_id: 'run', text })}\n\n`
const done = bytes.encode('event: done\ndata: {"usage":null,"rounds":1,"duration_sec":1}\n\n')

test('silent SSE reconnects with the last processed ID and ignores duplicate events', async (t) => {
  t.mock.timers.enable({ apis: ['setTimeout'] })
  const streams = mockStreams(t)
  const cursor = { cursor: 0 }
  const received = []
  const reconnecting = []
  const result = streamRun(
    'a',
    'run',
    cursor,
    new AbortController().signal,
    (event) => received.push(event.text),
    (state) => reconnecting.push(state),
  )
  const original = bytes.encode(answer(1, '☀'))
  const split = original.indexOf(0xe2) + 1
  streams[0].controller.enqueue(original.slice(0, split))
  streams[0].controller.enqueue(original.slice(split))
  await settle()
  assert.equal(cursor.cursor, 1)
  t.mock.timers.tick(35_000)
  await settle()
  assert.equal(streams[0].signal.reason.name, 'TimeoutError')
  assert.equal(reconnecting.at(-1), true)
  t.mock.timers.tick(500)
  await settle()
  assert.equal(streams[1].headers['Last-Event-ID'], '1')
  streams[1].controller.enqueue(bytes.encode(answer(1, 'duplicate') + answer(2, 'next')))
  streams[1].controller.enqueue(done)
  assert.equal((await result).kind, 'done')
  assert.deepEqual(received, ['☀', 'next'])
  assert.equal(reconnecting.at(-1), false)
  assert.equal(streams[1].cancelled, true)
  t.mock.timers.tick(40_000)
  assert.equal(streams[1].signal.aborted, false)
})

test('lifecycle events are processed without interrupting replay or losing the SSE cursor', async (t) => {
  const streams = mockStreams(t)
  const cursor = { cursor: 0 }
  const received = []
  const lifecycle = (id, kind, fields = {}) =>
    `id: ${id}\nevent: ${kind}\ndata: ${JSON.stringify({ kind, round: 1, attempt_id: 'run', ...fields })}\n\n`
  const first = readEvents('/events', cursor, new AbortController().signal, (event) =>
    received.push(event.kind),
  )
  const result = {
    name: 'lookup',
    arguments: {},
    call_id: 'tool-1',
  }
  streams[0].controller.enqueue(
    bytes.encode(
      lifecycle(1, 'round_started') +
        lifecycle(2, 'thinking_done') +
        answer(3, 'Working') +
        lifecycle(4, 'round_resolved', { has_tool_calls: true }) +
        lifecycle(5, 'tool_started', result),
    ),
  )
  streams[0].controller.close()
  await assert.rejects(first, /closed before the run finished/)
  assert.equal(cursor.cursor, 5)

  const resumed = readEvents('/events', cursor, new AbortController().signal, (event) =>
    received.push(event.kind),
  )
  assert.equal(streams[1].headers['Last-Event-ID'], '5')
  streams[1].controller.enqueue(
    bytes.encode(
      lifecycle(5, 'tool_started', result) +
        lifecycle(6, 'tool_call', { ...result, result: 'OK', artifact_ref: null, is_error: false }),
    ),
  )
  streams[1].controller.enqueue(done)
  assert.equal((await resumed).kind, 'done')
  assert.deepEqual(received, [
    'round_started',
    'thinking_done',
    'answer',
    'round_resolved',
    'tool_started',
    'tool_call',
  ])
  assert.equal(cursor.cursor, 6)
})

test('heartbeat chunks keep long SSE open and an intentional abort clears the idle timer', async (t) => {
  t.mock.timers.enable({ apis: ['setTimeout'] })
  const streams = mockStreams(t)
  const controller = new AbortController()
  const cursor = { cursor: 0 }
  const ended = assert.rejects(
    readEvents('/events', cursor, controller.signal, () =>
      assert.fail('Heartbeat is not an agent event'),
    ),
    { name: 'AbortError' },
  )
  for (let i = 0; i < 5; i++) {
    t.mock.timers.tick(15_000)
    streams[0].controller.enqueue(bytes.encode(': heartbeat\n\n'))
    await settle()
    assert.equal(streams[0].signal.aborted, false)
  }
  assert.equal(cursor.cursor, 0)
  controller.abort()
  await ended
  t.mock.timers.tick(40_000)
  assert.equal(streams.length, 1)
  assert.equal(streams[0].signal.reason.name, 'AbortError')
})
