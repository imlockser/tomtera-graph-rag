import assert from 'node:assert/strict'
import { after, test } from 'node:test'
import { fileURLToPath } from 'node:url'
import { createPinia, setActivePinia } from 'pinia'
import { createServer } from 'vite'

process.env.VITE_API_BASE_URL = 'http://backend.test'

const server = await createServer({
  root: fileURLToPath(new URL('../', import.meta.url)),
  configFile: false,
  optimizeDeps: { noDiscovery: true },
  server: { middlewareMode: true, ws: false, watch: null },
})
after(() => server.close())
const { useChatStore } = await server.ssrLoadModule('/src/chat/store.ts')

const timestamp = '2026-01-01T10:00:00Z'

function conversation(id) {
  return { id, title: 'Conversation', created_at: timestamp, updated_at: timestamp }
}

function savedTurn(id, run_number) {
  return {
    id,
    run_number,
    created_at: timestamp,
    data: { kind: 'done', usage: null, rounds: 1, duration_sec: 1 },
  }
}

test('a late POST acknowledgement preserves a turn already recovered from history', async (t) => {
  let request
  const post = Promise.withResolvers()
  t.mock.method(globalThis, 'fetch', async (url, init) => {
    const path = new URL(url).pathname
    if (init?.method === 'POST') {
      request = JSON.parse(init.body)
      return post.promise
    }
    if (path === '/conversations') return Response.json([])
    if (path.endsWith('/events')) {
      return new Response('event: done\ndata: {"usage":null,"rounds":1,"duration_sec":1}\n\n', {
        headers: { 'Content-Type': 'text/event-stream' },
      })
    }
    return Response.json({
      ...conversation(path.split('/').at(-1)),
      artifacts: {},
      active_run: null,
      turns: path.endsWith('/a') && request ? [savedTurn(request.request_id, 1)] : [],
    })
  })

  setActivePinia(createPinia())
  const chat = useChatStore()
  await chat.open('a')
  const target = chat.current
  target.draft = 'Original question'
  const sent = chat.send(target)
  await Promise.resolve()
  assert.ok(request)

  await chat.open('b')
  await chat.open('a')
  assert.equal(target.live, null)
  target.draft = 'Next question'
  post.resolve(
    Response.json({
      conversation_id: 'a',
      run_id: request.request_id,
      run_number: 1,
      active: false,
      cancel_requested: false,
    }),
  )

  assert.equal(await sent, 'a')
  assert.equal(target.error, '')
  assert.equal(target.draft, 'Next question')
  assert.deepEqual(
    target.turns.map((turn) => turn.id),
    [request.request_id],
  )
})

test('replacing the first attempt does not return the run to the submitted phase', async (t) => {
  let stream
  t.mock.method(globalThis, 'fetch', async (url) => {
    const path = new URL(url).pathname
    if (path === '/conversations') return Response.json([])
    if (path.endsWith('/events')) {
      return new Response(
        new ReadableStream({
          start: (controller) => {
            stream = controller
          },
        }),
        {
          headers: { 'Content-Type': 'text/event-stream' },
        },
      )
    }
    return Response.json({
      ...conversation(path.split('/').at(-1)),
      artifacts: {},
      active_run: { run_id: 'run', run_number: 1, query: 'Question', cancel_requested: false },
      turns: [],
    })
  })

  setActivePinia(createPinia())
  const chat = useChatStore()
  await chat.open('a')
  const live = chat.current.live
  const sendEvent = async (id, kind, attempt_id, text) => {
    const data = JSON.stringify({ kind, attempt_id, round: 1, text })
    stream.enqueue(new TextEncoder().encode(`id: ${id}\nevent: ${kind}\ndata: ${data}\n\n`))
    await new Promise((resolve) => setImmediate(resolve))
  }

  try {
    assert.equal(live.streaming, false)
    await sendEvent(1, 'round_started', 'first')
    await sendEvent(2, 'answer', 'first', 'Partial answer')
    assert.equal(live.streaming, true)
    await sendEvent(3, 'round_started', 'second')
    assert.deepEqual(live.blocks, [])
    assert.equal(live.streaming, true)
  } finally {
    stream.enqueue(new TextEncoder().encode('event: done\ndata: {"usage":null,"rounds":1,"duration_sec":1}\n\n'))
    stream.close()
    await new Promise((resolve) => setImmediate(resolve))
  }
})

function mockCancellation(t) {
  const starts = []
  const streams = []
  const cancel = Promise.withResolvers()
  let latestRun
  let cancelledRun
  let createdConversation
  let firstPost = Promise.resolve()
  const routeLog = []
  t.mock.method(globalThis, 'fetch', async (url, init) => {
    const path = new URL(url).pathname
    routeLog.push([init?.method ?? 'GET', path])
    if (init?.method === 'POST' && path.endsWith('/cancel')) {
      cancelledRun = path.split('/').at(-2)
      return cancel.promise
    }
    if (init?.method === 'POST') {
      const request = JSON.parse(init.body)
      starts.push(request)
      latestRun = request.request_id
      const conversationId = path === '/conversations' ? latestRun : path.split('/')[2]
      await firstPost
      if (path === '/conversations') {
        createdConversation = conversation(conversationId)
      }
      return Response.json(
        {
          conversation_id: conversationId,
          run_id: request.request_id,
          run_number: starts.length + 1,
          title: 'Conversation',
          active: true,
          cancel_requested: false,
        },
        { status: 202 },
      )
    }
    if (path === '/conversations')
      return Response.json(createdConversation ? [createdConversation] : [])
    if (path.endsWith('/saved/events')) {
      return new Response('event: done\ndata: {"usage":null,"rounds":1,"duration_sec":1}\n\n', {
        headers: { 'Content-Type': 'text/event-stream' },
      })
    }
    if (path.endsWith('/events')) {
      const body = new ReadableStream({
        start(controller) {
          streams.push({ controller, headers: init.headers })
          init.signal.addEventListener('abort', () => controller.error(init.signal.reason), {
            once: true,
          })
        },
      })
      return new Response(body, { headers: { 'Content-Type': 'text/event-stream' } })
    }
    return Response.json({
      ...conversation(path.split('/').at(-1)),
      artifacts: {},
      active_run: null,
      turns: path === '/conversations/a' ? [savedTurn('saved', 1)] : [],
    })
  })

  setActivePinia(createPinia())
  const chat = useChatStore()

  async function emit(frame, close = false) {
    const stream = streams.at(-1)
    stream.controller.enqueue(new TextEncoder().encode(frame))
    if (close) stream.controller.close()
    await new Promise((resolve) => setImmediate(resolve))
  }

  return {
    chat,
    starts,
    streams,
    cancel,
    routeLog,
    delayStart: (acknowledgement) => {
      firstPost = acknowledgement
    },
    event: (id, kind, fields) =>
      emit(
        `id: ${id}\nevent: ${kind}\ndata: ${JSON.stringify({ kind, round: 1, attempt_id: 'first', ...fields })}\n\n`,
      ),
    terminal: (kind) =>
      emit(
        `event: ${kind}\ndata: ${JSON.stringify(kind === 'done' ? { usage: null, rounds: 1, duration_sec: 1 } : { run_id: latestRun })}\n\n`,
        true,
      ),
    accepted: () =>
      cancel.resolve(
        Response.json({ run_id: cancelledRun }, { status: 202 }),
      ),
  }
}

for (const stage of ['queued', 'answer', 'tools']) {
  test(`cancelled rolls back a ${stage} run and sends again with a new UUID`, async (t) => {
    const fixture = mockCancellation(t)
    const { chat, starts, routeLog } = fixture
    const first = stage === 'queued'
    await chat.open(first ? null : 'a')
    const target = chat.current
    target.draft = 'Original question'
    const acknowledgement = Promise.withResolvers()
    fixture.delayStart(acknowledgement.promise)
    const sending = chat.send(target)
    assert.equal(starts.length, 1)
    assert.equal(target.live.query, 'Original question')
    assert.equal(target.live.accepted, false)
    acknowledgement.resolve()
    const conversationId = await sending

    if (stage !== 'queued') {
      await fixture.event(1, 'round_started')
      await fixture.event(2, 'answer', { text: 'Partial response' })
    }

    if (stage === 'tools') {
      await fixture.event(3, 'thinking', { text: 'Analysis' })
      await fixture.event(4, 'thinking_done')

      await fixture.event(5, 'round_resolved', {
        has_tool_calls: true,
      })

      await fixture.event(6, 'tool_started', {
        name: 'lookup',
        call_id: 'tool',
        arguments: {},
      })

      await fixture.event(7, 'tool_call', {
        name: 'lookup',
        call_id: 'tool',
        arguments: {},
        result: 'preview',
        artifact_ref: null,
        is_error: false,
      })

      target.draft = 'New text typed during generation'
    }
    const stopping = chat.stop(target)
    fixture.accepted()
    await stopping
    assert.equal(target.live.cancelRequested, true)
    assert.equal(target.draft, stage === 'tools' ? 'New text typed during generation' : '')
    await fixture.terminal('cancelled')
    assert.equal(target.live, null)
    assert.equal(target.unsaved.length, 0)
    assert.deepEqual(
      target.turns.map((turn) => turn.id),
      first ? [] : ['saved'],
    )
    assert.equal(target.id, conversationId)
    assert.equal(target.stopping, false)
    assert.equal(target.pending, null)
    assert.equal(
      target.draft,
      stage === 'tools'
        ? 'Original question\n\nNew text typed during generation'
        : 'Original question',
    )

    if (first) assert.ok(chat.conversations.some(({ id }) => id === conversationId))
    await chat.send(target)
    assert.equal(target.id, conversationId)
    assert.notEqual(starts[1].request_id, starts[0].request_id)
    assert.equal(starts[1].query.startsWith('Original question'), true)
    assert.ok(
      routeLog.some(
        ([method, path]) => method === 'POST' && path === `/conversations/${conversationId}/runs`,
      ),
    )
    assert.ok(routeLog.every(([method]) => method !== 'DELETE'))
    await fixture.terminal('done')
  })
}

test('reconnects after an SSE close and restores the draft only in the cancelled conversation', async (t) => {
  const fixture = mockCancellation(t)
  const { chat, streams } = fixture
  await chat.open('a')
  const target = chat.current
  target.draft = 'Original question'
  await chat.send(target)
  await fixture.event(1, 'round_started')
  await fixture.event(2, 'answer', { text: 'Partial response' })
  const stopping = chat.stop(target)
  fixture.accepted()
  await stopping

  streams[0].controller.close()
  await new Promise((resolve) => setImmediate(resolve))
  assert.equal(target.reconnecting, true)
  assert.equal(target.live.cancelRequested, true)
  assert.equal(target.draft, '')

  await chat.open('b')
  const other = chat.current
  other.draft = 'Other conversation'
  await chat.open('a')
  await new Promise((resolve) => setImmediate(resolve))
  assert.equal(streams.length, 2)
  assert.equal(streams[1].headers['Last-Event-ID'], '2')
  await fixture.terminal('cancelled')
  assert.equal(target.draft, 'Original question')
  assert.equal(other.draft, 'Other conversation')
})

test('done preserves the turn even when the cancellation acknowledgement is delayed', async (t) => {
  const fixture = mockCancellation(t)
  const { chat, starts } = fixture
  await chat.open('a')
  const target = chat.current
  target.draft = 'Original question'
  await chat.send(target)
  const stopping = chat.stop(target)
  await fixture.event(1, 'round_started')
  await fixture.event(2, 'answer', { text: 'Complete response' })
  await fixture.terminal('done')
  assert.equal(target.stopping, false)
  assert.equal(target.draft, '')
  assert.equal(target.turns.at(-1).blocks[0].text, 'Complete response')
  target.draft = 'Next question'
  await chat.send(target)
  fixture.accepted()
  await stopping
  assert.equal(target.live.id, starts[1].request_id)
  assert.equal(target.live.cancelRequested, false)
  await fixture.terminal('done')
})

test('active runs connect and can be stopped while cached and slow history loads', async (t) => {
  const replays = new Map()
  const requested = []
  let activeController
  let openCount = 0
  t.mock.method(globalThis, 'fetch', async (url, init) => {
    const path = new URL(url).pathname
    if (path === '/conversations') return Response.json([])
    if (path.endsWith('/cancel'))
      return Response.json({ run_id: 'live' })
    if (path.endsWith('/events')) {
      const id = path.split('/').at(-2)
      requested.push(id)
      if (id === 'cached') return completedStream()
      if (id === 'live') {
        return new Response(
          new ReadableStream({
            start(controller) {
              activeController = controller
            },
          }),
          { headers: { 'Content-Type': 'text/event-stream' } },
        )
      }
      const replay = Promise.withResolvers()
      replays.set(id, { ...replay, signal: init.signal })
      return replay.promise
    }
    if (path === '/conversations/b')
      return Response.json({
        ...conversation('b'),
        turns: [],
        artifacts: {},
        active_run: null,
      })
    openCount++
    return Response.json({
      ...conversation('a'),
      turns: [
        savedTurn('cached', 1),
        ...(openCount > 1
          ? ['slow1', 'slow2', 'slow3', 'slow4'].map((id, i) => savedTurn(id, i + 2))
          : []),
      ],
      artifacts: {},
      active_run:
        openCount > 1
          ? { run_id: 'live', run_number: 6, cancel_requested: false, query: 'New prompt' }
          : null,
    })
  })

  setActivePinia(createPinia())
  const chat = useChatStore()
  await chat.open('a')
  const target = chat.current
  const cached = target.turns[0]
  await chat.open('b')
  const opening = chat.open('a')
  await settle()
  assert.deepEqual(requested, ['cached', 'live', 'slow1', 'slow2'])
  assert.deepEqual(target.turns, [cached])
  assert.equal(target.loading, false)
  assert.equal(target.historyLoading, true)
  assert.equal(target.live.accepted, true)
  await chat.stop(target)
  assert.equal(target.live.cancelRequested, true)

  activeController.enqueue(new TextEncoder().encode('event: done\ndata: {"usage":null,"rounds":1,"duration_sec":1}\n\n'))
  activeController.close()
  await settle()
  const completed = target.turns.at(-1)
  assert.equal(completed.id, 'live')

  replays.get('slow2').resolve(completedStream())
  await settle()
  replays.get('slow1').resolve(completedStream())
  await settle()
  assert.deepEqual(
    target.turns.map((turn) => turn.id),
    ['cached', 'slow1', 'slow2', 'live'],
  )
  assert.equal(target.turns.at(-1), completed)
  assert.deepEqual(requested, ['cached', 'live', 'slow1', 'slow2', 'slow3', 'slow4'])

  await chat.open('b')
  for (const id of ['slow3', 'slow4']) {
    assert.equal(replays.get(id).signal.aborted, true)
    // Even a response delivered after abort must not be committed.
    replays.get(id).resolve(completedStream())
  }
  await opening
  assert.deepEqual(
    target.turns.map((turn) => turn.id),
    ['cached', 'slow1', 'slow2', 'live'],
  )
  assert.equal(chat.current.id, 'b')
  assert.deepEqual(chat.current.turns, [])
})

function settle() {
  return new Promise((resolve) => setImmediate(resolve))
}

function completedStream() {
  return new Response('event: done\ndata: {"usage":null,"rounds":1,"duration_sec":1}\n\n', {
    headers: { 'Content-Type': 'text/event-stream' },
  })
}

test('invalid HTTP response leaves the existing conversation list and history intact', async (t) => {
  let invalid = false
  t.mock.method(globalThis, 'fetch', async (url) => {
    const path = new URL(url).pathname
    if (path === '/conversations') return Response.json(invalid ? {} : [conversation('a')])
    if (path.endsWith('/events')) return completedStream()
    return Response.json({
      ...conversation('a'),
      turns: invalid ? [{ id: 'broken' }] : [savedTurn('cached', 1)],
      artifacts: {},
      active_run: null,
    })
  })
  setActivePinia(createPinia())
  const chat = useChatStore()
  await chat.loadList()
  await chat.open('a')
  invalid = true
  await chat.loadList()
  await chat.readHistory(chat.current)
  assert.deepEqual(chat.conversations, [conversation('a')])
  assert.deepEqual(
    chat.current.turns.map((turn) => turn.id),
    ['cached'],
  )
  assert.match(chat.listError, /unexpected format/)
  assert.match(chat.current.loadError, /unexpected format/)
})

test('retrying a timed-out start preserves both query and request ID', async (t) => {
  t.mock.timers.enable({ apis: ['setTimeout'] })
  const starts = []
  t.mock.method(globalThis, 'fetch', async (url, init) => {
    if (init.method === 'POST') {
      const request = JSON.parse(init.body)
      starts.push(request)
      if (starts.length === 1)
        return new Promise((_, reject) => {
          init.signal.addEventListener('abort', () => reject(init.signal.reason), { once: true })
        })
      return Response.json(
        {
          conversation_id: request.request_id,
          run_id: request.request_id,
          run_number: 1,
          active: false,
          cancel_requested: false,
        },
        { status: 202 },
      )
    }
    return new URL(url).pathname.endsWith('/events') ? completedStream() : Response.json([])
  })
  setActivePinia(createPinia())
  const chat = useChatStore()
  const target = chat.current
  target.draft = 'Original question'
  const first = chat.send(target)
  t.mock.timers.tick(15_000)
  await first
  assert.match(target.error, /timed out/)
  assert.equal(target.starting, false)
  assert.deepEqual(target.pending.request, starts[0])
  target.draft = 'Different draft'
  await chat.send(target)
  await settle()
  assert.deepEqual(starts, [starts[0], starts[0]])
  assert.equal(target.pending, null)
})

test('details and rename synchronize the list without stale reads overwriting newer metadata', async (t) => {
  const withTitle = (title, updated_at) => ({ ...conversation('a'), title, updated_at })
  const initial = withTitle('From list', '2026-01-02T10:00:00.000100Z')
  const detail = withTitle('From details', '2026-01-02T10:00:00.000300Z')
  const renamed = withTitle('Renamed', '2026-01-02T10:00:00.000400Z')
  const latest = withTitle('Latest rename', '2026-01-02T10:00:00.000500Z')
  const other = { ...conversation('b'), updated_at: '2026-01-02T10:00:00.000200Z' }
  let list = Promise.resolve([other, initial])
  let get = Promise.resolve({ ...detail, artifacts: {}, active_run: null, turns: [] })
  let listCalls = 0

  t.mock.method(globalThis, 'fetch', async (url, init) => {
    const path = new URL(url).pathname
    if (path === '/conversations') {
      listCalls++
      return Response.json(await list)
    }
    if (init?.method === 'PATCH') {
      return Response.json(JSON.parse(init.body).title === 'Renamed' ? renamed : latest)
    }
    if (init?.method === 'DELETE') return new Response(null, { status: 204 })
    return Response.json(await get)
  })

  setActivePinia(createPinia())
  const chat = useChatStore()
  await chat.loadList()
  await chat.open('a')
  assert.deepEqual(chat.conversations, [detail, other])

  const oldList = Promise.withResolvers()
  list = oldList.promise
  const listing = chat.loadList()
  await chat.rename('a', 'Renamed')
  assert.deepEqual(chat.conversations, [renamed, other])
  oldList.resolve([other, initial])
  await listing
  assert.deepEqual(chat.conversations, [renamed, other])

  const oldDetail = Promise.withResolvers()
  get = oldDetail.promise
  const reading = chat.readHistory(chat.current)
  await chat.rename('a', 'Latest rename')
  oldDetail.resolve({ ...detail, artifacts: {}, active_run: null, turns: [] })
  await reading
  assert.deepEqual(chat.conversations, [latest, other])

  const beforeDeletion = Promise.withResolvers()
  list = beforeDeletion.promise
  const listingBeforeDeletion = chat.loadList()
  await chat.remove('a')
  beforeDeletion.resolve([latest, other])
  await listingBeforeDeletion
  assert.deepEqual(chat.conversations, [other])
  assert.equal(listCalls, 3)
})

test('list refreshes on creation and persisted completion, while start and cancellation leave ordering intact', async (t) => {
  let records = [{ ...conversation('b'), updated_at: '2026-01-02T10:00:00Z' }, conversation('a')]
  let listCalls = 0
  let stream
  t.mock.method(globalThis, 'fetch', async (url, init) => {
    const path = new URL(url).pathname
    if (path === '/conversations' && init.method !== 'POST') {
      listCalls++
      return Response.json(records)
    }
    if (init?.method === 'POST') {
      if (path.endsWith('/cancel')) {
        return Response.json({ run_id: path.split('/').at(-2) })
      }
      const { request_id, query } = JSON.parse(init.body)
      const first = path === '/conversations'
      if (first)
        records = [
          { ...conversation(request_id), title: query, updated_at: '2026-01-04T10:00:00Z' },
          ...records,
        ]
      return Response.json(
        {
          conversation_id: first ? request_id : 'a',
          run_id: request_id,
          run_number: 1,
          active: true,
          cancel_requested: false,
        },
        { status: 202 },
      )
    }
    if (path.endsWith('/events'))
      return new Response(
        new ReadableStream({
          start(controller) {
            stream = controller
          },
        }),
        { headers: { 'Content-Type': 'text/event-stream' } },
      )
    return Response.json({ ...conversation('a'), artifacts: {}, active_run: null, turns: [] })
  })

  async function terminal(kind, data) {
    stream.enqueue(new TextEncoder().encode(`event: ${kind}\ndata: ${JSON.stringify(data)}\n\n`))
    stream.close()
    await settle()
  }

  setActivePinia(createPinia())
  const chat = useChatStore()
  await chat.loadList()
  await chat.open('a')
  const existing = chat.current
  existing.draft = 'Original question'
  await chat.send(existing)
  await chat.stop(existing)
  assert.equal(listCalls, 1)
  await terminal('cancelled', { run_id: existing.live.id })
  assert.equal(listCalls, 1)
  assert.deepEqual(
    chat.conversations.map(({ id }) => id),
    ['b', 'a'],
  )

  await chat.send(existing)
  const updated = { ...conversation('a'), updated_at: '2026-01-03T10:00:00Z' }
  records = [updated, records[0]]
  await terminal('done', { usage: null, rounds: 1, duration_sec: 1 })
  assert.equal(listCalls, 2)
  assert.deepEqual(chat.conversations, records)

  await chat.open(null)
  chat.current.draft = 'First question'
  const id = await chat.send(chat.current)
  await settle()
  assert.equal(listCalls, 3)
  assert.equal(chat.conversations[0].id, id)
  assert.equal(chat.conversations[0].updated_at, '2026-01-04T10:00:00Z')
  await terminal('cancelled', { run_id: id })
  assert.equal(listCalls, 3)
})

test('late creation cannot replace a reopened session after cancellation and a new draft', async (t) => {
  const post = Promise.withResolvers()
  let id
  let controller
  let cancelled = false
  let subscriptions = 0

  t.mock.method(globalThis, 'fetch', async (url, init) => {
    const path = new URL(url).pathname
    if (path === '/conversations' && init.method === 'POST') {
      id = JSON.parse(init.body).request_id
      return post.promise
    }
    if (path === '/conversations') return Response.json([conversation(id)])
    if (path.endsWith('/cancel')) {
      return Response.json({ run_id: id }, { status: 202 })
    }
    if (path.endsWith('/events')) {
      subscriptions++
      if (cancelled)
        return new Response(`event: cancelled\ndata: {"run_id":"${id}"}\n\n`, {
          headers: { 'Content-Type': 'text/event-stream' },
        })
      return new Response(
        new ReadableStream({
          start(stream) {
            controller = stream
          },
        }),
        {
          headers: { 'Content-Type': 'text/event-stream' },
        },
      )
    }
    return Response.json({
      ...conversation(id),
      turns: [],
      artifacts: {},
      active_run: cancelled
        ? null
        : { run_id: id, run_number: 1, query: 'First question', cancel_requested: false },
    })
  })

  setActivePinia(createPinia())
  const chat = useChatStore()
  chat.current.draft = 'First question'
  const sent = chat.send(chat.current)
  await chat.loadList()
  await chat.open(chat.conversations[0].id)
  const reopened = chat.current
  await chat.stop(reopened)
  controller.enqueue(new TextEncoder().encode(`event: cancelled\ndata: {"run_id":"${id}"}\n\n`))
  controller.close()
  await settle()
  cancelled = true
  assert.equal(reopened.draft, 'First question')
  reopened.draft = 'New unsent draft'

  post.resolve(
    Response.json(
      { conversation_id: id, run_id: id, run_number: 1, active: true, cancel_requested: false },
      { status: 202 },
    ),
  )
  assert.equal(await sent, id)
  await chat.open(null)
  assert.equal(chat.current.pending, null)
  await chat.open(id)
  await settle()

  assert.equal(chat.current, reopened)
  assert.equal(chat.current.draft, 'New unsent draft')
  assert.equal(chat.current.live, null)
  assert.deepEqual(chat.current.turns, [])
  assert.equal(subscriptions, 1)
})

test('history retry preserves partial history and the active stream, and deduplicates clicks', async (t) => {
  const retryResponse = Promise.withResolvers()
  let oldRequests = 0
  let liveRequests = 0
  let activeSignal
  let liveController
  let metadataRequests = 0
  const headers = { 'Content-Type': 'text/event-stream' }
  const bytes = new TextEncoder()
  const answer =
    'id: 1\nevent: round_started\ndata: {"kind":"round_started","round":1,"attempt_id":"old"}\n\n' +
    'id: 2\nevent: answer\ndata: {"kind":"answer","round":1,"attempt_id":"old","text":"Archived answer"}\n\n'

  t.mock.method(globalThis, 'fetch', async (url, init) => {
    assert.equal(init?.method ?? 'GET', 'GET')
    const path = new URL(url).pathname
    if (path === '/conversations') return Response.json([])
    if (path.endsWith('/old/events')) {
      oldRequests++
      return oldRequests === 1 ? new Response(answer, { headers }) : retryResponse.promise
    }
    if (path.endsWith('/live/events')) {
      liveRequests++
      activeSignal = init.signal
      return new Response(
        new ReadableStream({
          start(controller) {
            liveController = controller
          },
        }),
        { headers },
      )
    }
    metadataRequests++
    return Response.json({
      ...conversation('a'),
      turns: [savedTurn('old', 1)],
      artifacts: {},
      active_run: { run_id: 'live', run_number: 2, query: 'Current run', cancel_requested: false },
    })
  })

  setActivePinia(createPinia())
  const chat = useChatStore()
  await chat.open('a')
  const target = chat.current
  const live = target.live
  const incomplete = target.turns[0]
  assert.equal(incomplete.blocks[0].text, 'Archived answer')
  assert.equal(incomplete.blocks.at(-1).id, 'unavailable')

  try {
    const retry = chat.retryHistory(target)
    await chat.retryHistory(target)
    assert.equal(oldRequests, 2)
    assert.equal(target.historyLoading, true)
    assert.equal(target.turns[0], incomplete)
    assert.equal(target.live, live)
    assert.equal(activeSignal.aborted, false)
    retryResponse.resolve(
      new Response(answer + 'event: done\ndata: {"usage":null,"rounds":1,"duration_sec":1}\n\n', { headers }),
    )
    await retry

    assert.equal(target.historyLoading, false)
    assert.deepEqual(
      target.turns.map((turn) => turn.id),
      ['old'],
    )
    assert.equal(target.turns[0].blocks.length, 1)
    assert.equal(target.turns[0].blocks[0].text, 'Archived answer')
    assert.equal(metadataRequests, 1)
    assert.equal(liveRequests, 1)
    assert.equal(target.live, live)
  } finally {
    liveController.enqueue(bytes.encode('event: cancelled\ndata: {"run_id":"live"}\n\n'))
    liveController.close()
    await settle()
  }
})

test('a failed details GET still resumes the known SSE cursor and handles cancellation', async (t) => {
  const subscriptions = []
  let failDetails = false
  let liveController
  const bytes = new TextEncoder()

  t.mock.method(globalThis, 'fetch', async (url, init) => {
    const path = new URL(url).pathname
    if (path.endsWith('/cancel')) {
      return Response.json({ run_id: 'live' }, { status: 202 })
    }
    assert.equal(init?.method ?? 'GET', 'GET')
    if (path.endsWith('/events')) {
      subscriptions.push(init.headers)
      return new Response(
        new ReadableStream({
          start(controller) {
            liveController = controller
            init.signal.addEventListener('abort', () => controller.error(init.signal.reason), {
              once: true,
            })
          },
        }),
        { headers: { 'Content-Type': 'text/event-stream' } },
      )
    }
    if (path === '/conversations/a' && failDetails)
      return Response.json({ error: 'Unavailable' }, { status: 503 })
    const id = path.split('/').at(-1)
    return Response.json({
      ...conversation(id),
      turns: [],
      artifacts: {},
      active_run:
        id === 'a'
          ? { run_id: 'live', run_number: 1, query: 'Restore me', cancel_requested: false }
          : null,
    })
  })

  setActivePinia(createPinia())
  const chat = useChatStore()
  await chat.open('a')
  liveController.enqueue(
    bytes.encode(
      'id: 1\nevent: round_started\ndata: {"kind":"round_started","round":1,"attempt_id":"live"}\n\n',
    ),
  )
  await settle()
  await chat.open('b')
  failDetails = true
  await chat.open('a')
  const target = chat.current
  assert.equal(target.loadError, 'Unavailable')
  assert.equal(subscriptions.length, 2)
  assert.equal(subscriptions[1]['Last-Event-ID'], '1')

  await chat.stop(target)
  assert.equal(target.live.cancelRequested, true)
  liveController.enqueue(bytes.encode('event: cancelled\ndata: {"run_id":"live"}\n\n'))
  liveController.close()
  await settle()
  assert.equal(target.live, null)
  assert.equal(target.draft, 'Restore me')
  assert.equal(subscriptions.length, 2)
})
