import { defineStore } from 'pinia'
import { reactive, ref, watch } from 'vue'
import {
  ApiError,
  RequestTimeoutError,
  ResponseFormatError,
  api,
  type Artifact,
  type Conversation,
  type StartRequest,
} from './api'
import { resolveArtifactData } from './artifact-data'
import { applyEvent, isArtifactRef, type ChatTurn, type StreamContent } from './events'
import { readEvents, streamRun } from './sse'
import {
  forgetPrompt,
  forgetPrompts,
  readPending,
  readPrompt,
  rememberPrompt,
  savePending,
} from './storage'

interface LiveRun extends ChatTurn, StreamContent {
  query: string
  cursor: number
  cancelRequested: boolean
  accepted: boolean
  streaming: boolean
}

interface Session {
  key: string
  id: string | null
  draft: string
  turns: ChatTurn[]
  unsaved: ChatTurn[]
  artifacts: Map<string, Artifact>
  artifactRequests: Map<string, AbortController>
  // Superseded refs and finalized run prefixes must not come back through a bulk GET.
  invalidatedArtifactKeys: Set<string>
  live: LiveRun | null
  pending: { id: string | null; request: StartRequest } | null
  loading: boolean
  historyLoading: boolean
  starting: boolean
  stopping: boolean
  reconnecting: boolean
  error: string
  loadError: string
  streamError: string
}

function session(id: string | null): Session {
  const request = readPending(id)
  return reactive({
    key: id ?? crypto.randomUUID(),
    id,
    draft: request?.query ?? '',
    turns: [],
    unsaved: [],
    artifacts: new Map(),
    artifactRequests: new Map(),
    invalidatedArtifactKeys: new Set(),
    live: null,
    pending: request ? { id, request } : null,
    loading: false,
    historyLoading: false,
    starting: false,
    stopping: false,
    reconnecting: false,
    error: request ? 'Message delivery was not confirmed.' : '',
    loadError: '',
    streamError: '',
  })
}

function liveRun(
  id: string,
  query: string,
  number: number,
  cancelRequested: boolean,
  accepted: boolean,
): LiveRun {
  return {
    id,
    number,
    query,
    cancelRequested,
    accepted,
    streaming: false,
    cursor: 0,
    blocks: [],
    attempts: {},
    failure: '',
  }
}

export function errorMessage(error: unknown) {
  if (
    error instanceof ApiError ||
    error instanceof RequestTimeoutError ||
    error instanceof ResponseFormatError
  )
    return error.message
  return 'Could not reach the server.'
}

function compareUpdatedAt(a: Conversation, b: Conversation) {
  const millis = Date.parse(a.updated_at) - Date.parse(b.updated_at)
  // PostgreSQL timestamps can distinguish updates within the same millisecond.
  const remainder = (date: string) => Number(`0.${date.match(/\.\d{3}(\d+)/)?.[1] ?? '0'}`)
  return millis || remainder(a.updated_at) - remainder(b.updated_at)
}

function newerMetadata(incoming: Conversation, current?: Conversation, before?: Conversation) {
  if (!current) return incoming
  const order = compareUpdatedAt(incoming, current)
  return order < 0 || (order === 0 && current !== before) ? current : incoming
}

function sortConversations(items: Conversation[]) {
  return items.sort((a, b) => compareUpdatedAt(b, a) || a.id.localeCompare(b.id))
}

function historyUnavailable(turn: ChatTurn) {
  return turn.blocks.some((block) => block.id === 'unavailable')
}

function artifactRunPrefix(ref: string) {
  return ref.slice(0, ref.indexOf('_') + 1)
}

function discardArtifact(target: Session, ref: string) {
  target.artifactRequests.get(ref)?.abort()
  target.artifactRequests.delete(ref)
  target.artifacts.delete(ref)
}

function discardRunArtifacts(target: Session, runNumber: number) {
  const prefix = `r${runNumber}_`
  target.invalidatedArtifactKeys.add(prefix)
  for (const ref of new Set([...target.artifacts.keys(), ...target.artifactRequests.keys()])) {
    if (ref.startsWith(prefix)) discardArtifact(target, ref)
  }
}

export const useChatStore = defineStore('chat', () => {
  const conversations = ref<Conversation[]>([])
  const listLoading = ref(false)
  const listError = ref('')
  const sessions = new Map<string, Session>()
  const removedIds = new Set<string>()
  const activeRuns = reactive(new Map<string, string>())
  const activityPolling = ref(false)
  const activityRequests = new Map<string, AbortController>()
  let draft = session(null)
  const current = ref(draft)
  let connection: AbortController | undefined
  let historyConnection: AbortController | undefined
  let listVersion = 0

  function updateActivity(id: string, runId?: string) {
    if (runId) activeRuns.set(id, runId)
    else activeRuns.delete(id)
  }

  watch(
    () =>
      activityPolling.value &&
      [...activeRuns.keys()].some((id) => id !== current.value.id?.toLowerCase()),
    (shouldPoll, _, onCleanup) => {
      if (!shouldPoll) return
      const timer = setInterval(() => {
        activeRuns.forEach(async (runId, id) => {
          if (id === current.value.id?.toLowerCase() || activityRequests.has(id)) return
          const controller = new AbortController()
          activityRequests.set(id, controller)
          try {
            const { active_run } = await api.getActiveRun(id, controller.signal)
            if (!controller.signal.aborted && activeRuns.get(id) === runId) {
              updateActivity(id, active_run?.run_id)
            }
          } catch {
            // A failed request does not confirm that the run ended.
          } finally {
            activityRequests.delete(id)
          }
        })
      }, 3000)
      onCleanup(() => {
        clearInterval(timer)
        for (const controller of activityRequests.values()) controller.abort()
      })
    },
  )

  function updateMetadata(incoming: Conversation, before?: Conversation) {
    if (removedIds.has(incoming.id)) return
    const current = conversations.value.find((item) => item.id === incoming.id)
    const updated = newerMetadata(incoming, current, before)
    if (updated === current) return
    conversations.value = sortConversations([
      ...conversations.value.filter((item) => item.id !== incoming.id),
      updated,
    ])
  }

  async function loadList() {
    const version = ++listVersion
    const before = new Map(conversations.value.map((item) => [item.id, item]))
    listLoading.value = true
    listError.value = ''
    try {
      const items = await api.list()
      if (version !== listVersion) return
      const current = new Map(conversations.value.map((item) => [item.id, item]))
      const merged = new Map<string, Conversation>()
      for (const item of items) {
        if (!removedIds.has(item.id))
          merged.set(item.id, newerMetadata(item, current.get(item.id), before.get(item.id)))
      }
      for (const [id, item] of current) {
        if (!merged.has(id) && item !== before.get(id)) merged.set(id, item)
      }
      conversations.value = sortConversations([...merged.values()])
    } catch (error) {
      if (version === listVersion) listError.value = errorMessage(error)
    } finally {
      if (version === listVersion) listLoading.value = false
    }
  }

  function disconnect() {
    historyConnection?.abort()
    historyConnection = undefined
    current.value.loading = false
    current.value.historyLoading = false
    connection?.abort()
    connection = undefined
    current.value.reconnecting = false
  }

  async function loadArtifact(target: Session, ref: string, chartRef?: string) {
    const id = target.id
    if (
      !id ||
      !isArtifactRef(ref) ||
      removedIds.has(id) ||
      target.artifacts.has(ref) ||
      target.artifactRequests.has(ref) ||
      target.invalidatedArtifactKeys.has(artifactRunPrefix(ref))
    ) {
      return
    }

    const hasRef = (reference: string) => {
      const matches = (turn: ChatTurn) =>
        turn.blocks.some((block) => block.type === 'tool' && block.artifact_ref === reference)
      return (target.live && matches(target.live)) || target.turns.some(matches)
    }
    if (!hasRef(ref)) {
      if (!chartRef || !hasRef(chartRef) || target.invalidatedArtifactKeys.has(ref)) return
      const chart = target.artifacts.get(chartRef)
      if (chart?.kind !== 'chart') return
      try {
        if (resolveArtifactData(chart).artifact_ref !== ref) return
      } catch {
        return
      }
    }

    const controller = new AbortController()
    target.artifactRequests.set(ref, controller)
    try {
      const artifact = await api.getArtifact(id, ref, controller.signal)
      if (target.id === id && target.artifactRequests.get(ref) === controller) {
        if (!target.artifacts.has(ref)) target.artifacts.set(ref, artifact)
        target.invalidatedArtifactKeys.delete(ref)
      }
    } catch {
      // The tool keeps its ref and can request the artifact again explicitly.
    } finally {
      if (target.artifactRequests.get(ref) === controller) target.artifactRequests.delete(ref)
    }
  }

  async function replayHistory(
    target: Session,
    id: string,
    missing: Pick<ChatTurn, 'id' | 'number' | 'completion'>[],
    signal: AbortSignal,
  ) {
    async function worker() {
      while (!signal.aborted) {
        const saved = missing.shift()
        if (!saved) return
        // The HTTP history projects out the agent output. Saved runs can still replay their SSE.
        const content: StreamContent & ChatTurn & { cursor: number } = {
          id: saved.id,
          number: saved.number,
          completion: saved.completion,
          query: readPrompt(id, saved.id),
          blocks: [],
          attempts: {},
          failure: '',
          cursor: 0,
        }
        try {
          const terminal = await readEvents(
            api.events(id, saved.id),
            content,
            // Heartbeats keep the idle timer alive even when a replay never reaches its terminal event.
            AbortSignal.any([signal, AbortSignal.timeout(10_000)]),
            (event, cursor) => applyEvent(content, event, cursor),
          )
          if (terminal.kind !== 'done') throw new Error('Saved run did not complete successfully.')
        } catch {
          if (signal.aborted) return
          content.blocks.push({
            id: 'unavailable',
            type: 'notice',
            text: 'This response could not be fully loaded.',
            error: true,
          })
        }
        if (signal.aborted) return
        const previous = target.turns.find((turn) => turn.id === saved.id)
        if (previous && (!historyUnavailable(previous) || historyUnavailable(content))) continue
        target.turns = [...target.turns.filter((turn) => turn.id !== saved.id), content].sort(
          (a, b) => a.number - b.number,
        )
      }
    }

    await Promise.all([worker(), worker()])
  }

  async function retryHistory(target: Session) {
    if (!target.id || historyConnection || target !== current.value) return
    const missing = target.turns.filter(historyUnavailable)
    if (!missing.length) return
    const controller = new AbortController()
    historyConnection = controller
    target.historyLoading = true
    try {
      await replayHistory(target, target.id, missing, controller.signal)
    } finally {
      if (historyConnection === controller) {
        historyConnection = undefined
        target.historyLoading = false
      }
    }
  }

  async function readHistory(target: Session) {
    if (!target.id || historyConnection || target !== current.value) return
    const liveAtOpen = target.live
    const id = target.id
    const activityId = id.toLowerCase()
    const activityAtOpen = activeRuns.get(activityId)
    const before = conversations.value.find((item) => item.id === id.toLowerCase())
    const controller = new AbortController()
    historyConnection = controller
    target.loading = true
    target.loadError = ''
    try {
      const detail = await api.get(id, controller.signal)
      if (controller.signal.aborted) return
      for (const [ref, artifact] of Object.entries(detail.artifacts)) {
        if (
          !target.artifacts.has(ref) &&
          !target.invalidatedArtifactKeys.has(ref) &&
          !target.invalidatedArtifactKeys.has(artifactRunPrefix(ref))
        ) {
          target.artifacts.set(ref, artifact)
        }
      }
      const { id: conversationId, title, created_at, updated_at } = detail
      updateMetadata({ id: conversationId, title, created_at, updated_at }, before)
      if (activeRuns.get(activityId) === activityAtOpen) {
        updateActivity(activityId, detail.active_run?.run_id)
      }
      const request = target.pending?.request
      if (
        request &&
        (detail.active_run?.run_id === request.request_id ||
          detail.turns.some((turn) => turn.id === request.request_id))
      ) {
        rememberPrompt(id, request.request_id, request.query)
        savePending(id, null)
        target.pending = null
        target.starting = false
        target.draft = ''
        target.error = ''
      }
      if (target.live && detail.turns.some((turn) => turn.id === target.live?.id)) {
        target.live = null
        target.stopping = false
      }
      const active = detail.active_run
      if (
        active &&
        !detail.turns.some((turn) => turn.id === active.run_id) &&
        (target.live === liveAtOpen || target.live?.id === active.run_id)
      ) {
        rememberPrompt(id, active.run_id, active.query)
        if (target.live?.id === active.run_id) {
          target.live.number = active.run_number
          target.live.cancelRequested ||= active.cancel_requested
          target.live.accepted = true
        } else {
          target.live = liveRun(
            active.run_id,
            active.query,
            active.run_number,
            active.cancel_requested,
            true,
          )
          target.stopping = false
        }
      }
      const cached = new Map(target.turns.map((turn) => [turn.id, turn]))
      const missing = [...new Map(detail.turns.map((turn) => [turn.id, turn])).values()].filter(
        (turn) => {
          const previous = cached.get(turn.id)
          if (previous) previous.completion = turn.data
          return !previous || historyUnavailable(previous)
        },
      )
      target.historyLoading = missing.length > 0
      target.loading = false
      connect(target)

      await replayHistory(
        target,
        id,
        missing.map((turn) => ({ id: turn.id, number: turn.run_number, completion: turn.data })),
        controller.signal,
      )
    } catch (error) {
      if (!controller.signal.aborted) {
        target.loadError = errorMessage(error)
        target.loading = false
        connect(target)
      }
    } finally {
      if (historyConnection === controller) {
        historyConnection = undefined
        target.loading = false
        target.historyLoading = false
      }
    }
  }

  async function open(id: string | null) {
    if (id) activityRequests.get(id.toLowerCase())?.abort()
    const previous = current.value
    if (!id && draft.id) draft = session(null)
    let target = id ? sessions.get(id) : draft
    if (!target) {
      target = session(id)
      if (id) sessions.set(id, target)
    }
    if (target !== previous) {
      disconnect()
      current.value = target
    }
    if (id && (target !== previous || !target.live)) await readHistory(target)
    else connect(target)
  }

  function connect(target: Session) {
    const { id, live } = target
    if (target !== current.value || target.loading || connection || !id || !live?.accepted) return
    const controller = new AbortController()
    connection = controller
    target.streamError = ''
    void (async () => {
      try {
        const terminal = await streamRun(
          id,
          live.id,
          live,
          controller.signal,
          (event, cursor) => {
            const previous = live.blocks
            const tool = applyEvent(live, event, cursor)
            if (previous !== live.blocks) {
              const retained = new Set(live.blocks)
              for (const block of previous) {
                if (block.type === 'tool' && block.artifact_ref && !retained.has(block)) {
                  target.invalidatedArtifactKeys.add(block.artifact_ref)
                  discardArtifact(target, block.artifact_ref)
                }
              }
            }
            if (tool?.artifact_ref && !tool.is_error) void loadArtifact(target, tool.artifact_ref)
            live.streaming ||= live.blocks.length > 0
          },
          (reconnecting) => {
            target.reconnecting = reconnecting
          },
        )
        if (controller.signal.aborted || target.live !== live) return
        if ('run_id' in terminal && terminal.run_id !== live.id)
          throw new Error('Unexpected run ID.')
        if (terminal.kind !== 'done') discardRunArtifacts(target, live.number)
        const activityId = id.toLowerCase()
        if (activeRuns.get(activityId) === live.id) updateActivity(activityId)
        if (terminal.kind === 'done') {
          live.completion = terminal
          target.turns = [...target.turns.filter((turn) => turn.id !== live.id), live]
          // The accepted stream remains on screen. Opening this chat again loads authoritative history.
          void loadList()
        } else if (terminal.kind === 'cancelled') {
          target.draft =
            target.draft && target.draft !== live.query
              ? `${live.query}\n\n${target.draft}`
              : live.query
          target.error = ''
          forgetPrompt(id, live.id)
        } else {
          live.blocks.push({
            id: 'terminal',
            type: 'notice',
            text: live.failure || 'The agent could not complete this response.',
            error: true,
          })
          target.unsaved.push(live)
        }
        live.failure = ''
        target.stopping = false
        target.live = null
      } catch {
        if (!controller.signal.aborted) {
          target.streamError = 'The response was interrupted.'
        }
      } finally {
        if (connection === controller) {
          connection = undefined
          target.reconnecting = false
        }
      }
    })()
  }

  async function send(target: Session) {
    if (target.loading || target.loadError || target.starting || (target.live && !target.pending))
      return
    if (!target.pending) {
      const query = target.draft.trim()
      if (!query) return
      target.pending = { id: target.id, request: { request_id: crypto.randomUUID(), query } }
    }
    const { id, request } = target.pending
    savePending(id, request)
    target.error = ''
    target.streamError = ''
    target.starting = true
    target.live = liveRun(request.request_id, request.query, Infinity, false, false)
    try {
      const result = await api.start(id, request)
      if (target.pending?.request.request_id !== request.request_id) return target.id ?? undefined
      const existing = sessions.get(result.conversation_id)
      target.id = result.conversation_id
      savePending(id, null)
      target.pending = null
      target.draft = ''
      if (existing && existing !== target) {
        target.live = null
        return result.conversation_id
      }
      rememberPrompt(result.conversation_id, result.run_id, request.query)
      sessions.set(result.conversation_id, target)
      if (target.live?.id === result.run_id) {
        target.live.number = result.run_number
        target.live.accepted = true
        target.live.cancelRequested ||= result.cancel_requested
        if (result.active) updateActivity(result.conversation_id.toLowerCase(), result.run_id)
      }
      if (!id && !conversations.value.some((item) => item.id === result.conversation_id))
        void loadList()
      connect(target)
      return result.conversation_id
    } catch (error) {
      // History may have confirmed the request while the POST was in flight.
      if (target.pending?.request.request_id !== request.request_id) return target.id ?? undefined
      if (target.live?.id === request.request_id) target.live = null
      target.error = errorMessage(error)
      if (error instanceof ApiError && !error.retryable) {
        savePending(id, null)
        target.pending = null
        if (id && error.status === 409) await readHistory(target)
      }
    } finally {
      if (!target.pending || target.pending.request.request_id === request.request_id)
        target.starting = false
    }
  }

  async function stop(target: Session) {
    if (!target.id || !target.live?.accepted || target.stopping || target.live.cancelRequested)
      return
    const live = target.live
    target.stopping = true
    target.error = ''
    try {
      await api.cancel(target.id, live.id)
      if (target.live === live) live.cancelRequested = true
    } catch (error) {
      if (target.live === live) target.error = errorMessage(error)
    } finally {
      if (target.live === live) target.stopping = false
    }
  }

  async function rename(id: string, title: string) {
    const before = conversations.value.find((item) => item.id === id)
    const updated = await api.rename(id, title)
    updateMetadata(updated, before)
  }

  async function remove(id: string) {
    await api.remove(id)
    removedIds.add(id)
    activityRequests.get(id.toLowerCase())?.abort()
    updateActivity(id.toLowerCase())
    if (current.value.id === id) disconnect()
    const target = sessions.get(id)
    for (const controller of target?.artifactRequests.values() ?? []) controller.abort()
    target?.artifactRequests.clear()
    sessions.delete(id)
    forgetPrompts(id)
    savePending(id, null)
    conversations.value = conversations.value.filter((item) => item.id !== id)
  }

  return {
    conversations,
    activeRuns,
    activityPolling,
    listLoading,
    listError,
    current,
    loadList,
    readHistory,
    retryHistory,
    loadArtifact,
    open,
    connect,
    disconnect,
    send,
    stop,
    rename,
    remove,
  }
})
