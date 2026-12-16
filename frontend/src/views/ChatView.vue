<script setup lang="ts">
import {
  computed,
  nextTick,
  onBeforeUnmount,
  onMounted,
  ref,
  shallowRef,
  useTemplateRef,
  watch,
  type ComponentPublicInstance,
} from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useChatStore } from '@/chat/store'
import type { Block, RunCompletion } from '@/chat/events'
import ArtifactExplorer from '@/components/chat/ArtifactExplorer.vue'
import ArtifactViewer from '@/components/chat/ArtifactViewer.vue'
import ChatPrompt from '@/components/chat/ChatPrompt.vue'
import ChatSidebar from '@/components/chat/ChatSidebar.vue'
import MessageContent from '@/components/chat/MessageContent.vue'

const chat = useChatStore()
const route = useRoute()
const router = useRouter()
const mobileBreakpoint = window.matchMedia('(width < 64rem)')
const mobile = ref(mobileBreakpoint.matches)
const transcript = useTemplateRef<{
  scrollToBottom: (smooth?: boolean) => void
  scrollToMessage: (id: string, smooth?: boolean) => void
}>('transcript')
const explorerToggle = useTemplateRef<{ $el: HTMLElement }>('explorerToggle')
const current = computed(() => chat.current)
const routeId = computed(() => (typeof route.params.id === 'string' ? route.params.id : null))
const explorerOpen = ref(false)
const explorerPreference = 'agent-chat:artifacts-open'
try {
  explorerOpen.value = localStorage.getItem(explorerPreference) === 'true'
} catch {
  // Keep the default when browser storage is unavailable.
}
watch(explorerOpen, (open) => {
  try {
    localStorage.setItem(explorerPreference, String(open))
  } catch {
    // Keep the current preference in memory when storage is unavailable.
  }
})
const highlightedRequest = ref<string>()
let highlightTimer: ReturnType<typeof setTimeout> | undefined

function clearRequestHighlight() {
  clearTimeout(highlightTimer)
  highlightedRequest.value = undefined
}

function goToRequest(messageId: string) {
  const smooth = !window.matchMedia('(prefers-reduced-motion: reduce)').matches
  transcript.value?.scrollToMessage(messageId, smooth)
  clearRequestHighlight()
  highlightedRequest.value = messageId
  highlightTimer = setTimeout(clearRequestHighlight, 1800)
}

function closeExplorer() {
  explorerOpen.value = false
  void nextTick(() => explorerToggle.value?.$el.focus({ preventScroll: true }))
}

function openExplorer() {
  explorerOpen.value = true
  void nextTick(() =>
    document.getElementById('artifact-explorer-close')?.focus({ preventScroll: true }),
  )
}

const artifactOpen = ref(false)
const artifactSelection = shallowRef<{
  conversationId: string
  ref: string
  toolName: string
  trigger: HTMLElement | null
}>()
const canRetryArtifact = computed(() => {
  const selection = artifactSelection.value
  const { id, live, turns } = current.value
  if (!selection || selection.conversationId !== id) return false
  return [...turns, live].some((turn) =>
    turn?.blocks.some((block) => block.type === 'tool' && block.artifact_ref === selection.ref),
  )
})

watch(
  [routeId, () => current.value.id],
  () => {
    clearRequestHighlight()
    artifactOpen.value = false
    artifactSelection.value = undefined
  },
  { flush: 'sync' },
)

function openArtifact(artifactRef: string, toolName: string, event?: MouseEvent) {
  if (!current.value.id) return
  artifactSelection.value = {
    conversationId: current.value.id,
    ref: artifactRef,
    toolName,
    trigger: event?.currentTarget instanceof HTMLElement ? event.currentTarget : null,
  }
  artifactOpen.value = true
}

function finishArtifactClose() {
  if (artifactOpen.value) return
  const trigger = artifactSelection.value?.trigger
  artifactSelection.value = undefined
  if (trigger?.getClientRects().length) trigger.focus({ preventScroll: true })
}

const title = computed(
  () =>
    chat.conversations.find((item) => item.id === current.value.id?.toLowerCase())?.title ??
    (routeId.value ? 'Conversation' : 'New chat'),
)

type Message = {
  id: string
  role: 'user' | 'assistant'
  parts: { type: 'text'; text: string }[]
  ui?: { content: string }
  metadata?: { blocks?: Block[]; missingPrompt?: boolean; completion?: RunCompletion }
  awaitingResponse?: boolean
}

const orderedTurns = computed(() => {
  const { turns, unsaved, live } = current.value
  const ordered = [...turns, ...unsaved].sort((a, b) => a.number - b.number)
  if (live && !ordered.some((turn) => turn.id === live.id)) ordered.push(live)
  return ordered
})

const artifactRequestNumber = computed(() => {
  const ref = artifactSelection.value?.ref
  if (!ref) return undefined

  const index = orderedTurns.value.findIndex((turn) =>
    turn.blocks.some((block) => block.type === 'tool' && block.artifact_ref === ref),
  )

  return index >= 0 ? index + 1 : undefined
})

const messages = computed<Message[]>(() =>
  orderedTurns.value.flatMap((turn) => {
    const userId = `${turn.id}-user`
    const user: Message = {
      id: userId,
      role: 'user',
      parts: [{ type: 'text', text: turn.query ?? 'Original prompt unavailable' }],
      ui: userId === highlightedRequest.value ? { content: 'ring-2 ring-primary/60' } : undefined,
      metadata: turn.query === null ? { missingPrompt: true } : undefined,
    }
    if (!turn.blocks.length && !turn.completion) return [user]
    return [
      user,
      {
        id: `${turn.id}-assistant`,
        role: 'assistant',
        parts: [{ type: 'text', text: '' }],
        metadata: { blocks: turn.blocks, completion: turn.completion },
      },
    ]
  }),
)

// Render Thinking in the keyed assistant article and leave the native indicator outside the article layout.
// The submitted watcher still receives the user message as the last item in messages.
const nativeIndicator = { side: 'left', as: 'div', class: 'hidden' } as const
const renderedMessages = computed<Message[]>(() => {
  const live = current.value.live
  if (!live || messages.value.at(-1)?.id !== `${live.id}-user`) return messages.value

  return [
    ...messages.value,
    { id: `${live.id}-assistant`, role: 'assistant', parts: [], awaitingResponse: true },
  ]
})

const showWelcome = computed(
  () => !routeId.value && !current.value.id && !current.value.pending && !messages.value.length,
)

const status = computed(() => {
  const live = current.value.live
  if (!live) return 'ready'
  return live.streaming ? 'streaming' : 'submitted'
})
const promptDisabled = computed(() => {
  const { loading, loadError, starting, pending, live } = current.value
  return loading || !!loadError || starting || !!pending || !!live
})
const prompt = computed({
  get: () => {
    const { starting, pending, draft } = current.value
    return starting && pending ? '' : (pending?.request.query ?? draft)
  },
  set: (value: string) => {
    if (!current.value.pending) current.value.draft = value
  },
})
const stopping = computed(
  () => current.value.stopping || current.value.live?.cancelRequested === true,
)

const recovery = computed(() => {
  if (current.value.streamError) return 'reconnect'
  return current.value.pending && !current.value.starting ? 'retry' : undefined
})

watch(
  routeId,
  async (id, _, onCleanup) => {
    const previous = current.value
    const opening = chat.open(id)
    const target = current.value
    let canScroll = !target.live
    const stop = watch(
      () => target.live,
      (live) => {
        if (live) canScroll = false
      },
      { flush: 'sync' },
    )
    onCleanup(() => {
      canScroll = false
      stop()
    })
    await opening
    stop()
    if (!canScroll || routeId.value !== id || previous === target) return
    await nextTick()
    if (current.value === target && !target.loadError) transcript.value?.scrollToBottom(false)
  },
  { immediate: true },
)

function updateMobile(event: MediaQueryListEvent) {
  mobile.value = event.matches
}

onMounted(() => {
  mobileBreakpoint.addEventListener('change', updateMobile)
  chat.activityPolling = true
  void chat.loadList()
})
onBeforeUnmount(() => {
  mobileBreakpoint.removeEventListener('change', updateMobile)
  clearRequestHighlight()
  chat.activityPolling = false
  chat.disconnect()
})

async function send() {
  const target = current.value
  const from = routeId.value
  const id = await chat.send(target)
  if (id && !from && routeId.value === from && current.value === target) {
    await router.replace({ name: 'chat', params: { id } })
  }
}
</script>

<template>
  <UDashboardGroup unit="rem" class="relative h-dvh w-full [--nova-sidebar-width:19rem]">
    <ChatSidebar :mobile="mobile">
      <template #artifacts="{ active, close }">
        <ArtifactExplorer
          :key="current.key"
          embedded
          :open="active"
          :turns="orderedTurns"
          :live-id="current.live?.id"
          :artifacts="current.artifacts"
          @navigate="(messageId) => close(() => goToRequest(messageId))"
          @open-artifact="(ref, toolName) => close(() => openArtifact(ref, toolName))"
        />
      </template>
    </ChatSidebar>

    <UDashboardPanel
      id="chat"
      role="main"
      :ui="{
        root: current.id && explorerOpen ? undefined : 'lg:not-last:border-e-0',
        body: '@container min-h-0 gap-0 p-0 sm:p-0 scroll-pt-(--ui-header-height) [overflow-anchor:none]',
      }"
    >
      <template #header>
        <UDashboardNavbar
          data-chat-navbar
          :title="showWelcome ? undefined : title"
          :class="{ 'lg:hidden': showWelcome }"
          class="absolute inset-x-0 top-0 z-10 bg-default/40 dark:bg-default/60 backdrop-blur-md sm:px-4"
          :ui="{
            left: 'min-w-0 flex-1',
            title: 'block min-w-0 truncate',
          }"
        >
          <template #right>
            <UTooltip v-if="current.id && !explorerOpen" text="Open artifacts">
              <UButton
                ref="explorerToggle"
                icon="i-lucide-layers"
                aria-label="Open artifacts"
                aria-expanded="false"
                aria-controls="artifact-explorer"
                variant="ghost"
                color="neutral"
                square
                class="hidden lg:inline-flex"
                @click="openExplorer"
              />
            </UTooltip>
          </template>
        </UDashboardNavbar>
      </template>

      <template #body>
        <div
          class="mx-auto flex w-full max-w-3xl flex-1 flex-col px-2 sm:px-4"
          :class="{ 'mt-(--ui-header-height) pt-4 sm:pt-6': !showWelcome }"
        >
          <div
            v-if="(current.loading || current.historyLoading) && !messages.length"
            class="flex justify-center p-4 text-sm text-muted"
            role="status"
          >
            Loading conversation…
          </div>
          <UAlert
            v-if="current.loadError"
            role="alert"
            color="error"
            variant="soft"
            title="Could not load conversation"
            :description="current.loadError"
            :actions="[
              {
                label: 'Retry',
                color: 'error',
                size: 'xs',
                class: 'ms-auto',
                variant: 'outline',
                onClick: () => chat.readHistory(current),
              },
            ]"
          />

          <UChatMessages
            :key="current.key"
            ref="transcript"
            :messages="messages"
            :status="status"
            :assistant="nativeIndicator"
            :should-auto-scroll="false"
            :should-scroll-to-bottom="false"
            :auto-scroll="{
              class:
                'bg-default/40 dark:bg-default/60 backdrop-blur-md hover:bg-default/60 dark:hover:bg-default/80 transition-colors duration-150',
            }"
            :ui="{
              root: showWelcome ? 'justify-center' : undefined,
              footer: showWelcome
                ? 'static mt-0'
                : 'pb-4 after:absolute after:bottom-0 after:left-1/2 after:-z-10 after:h-4 after:w-[100cqw] after:-translate-x-1/2 after:bg-default',
            }"
          >
            <template #default="{ registerMessageRef }">
              <UChatMessage
                v-for="message in renderedMessages"
                :key="message.id"
                :ref="(el) => registerMessageRef(message.id, el as ComponentPublicInstance | null)"
                :id="message.id"
                :role="message.role"
                :parts="message.parts"
                :side="message.role === 'user' ? 'right' : 'left'"
                :variant="message.role === 'user' ? 'soft' : 'naked'"
                :ui="message.ui"
              >
                <template #content>
                  <template v-if="message.awaitingResponse">
                    <span
                      v-if="
                        status === 'submitted' && !current.live?.failure && !current.streamError
                      "
                      role="status"
                      class="flex items-center gap-2 text-sm text-muted"
                    >
                      <UIcon
                        name="i-lucide-loader-circle"
                        class="size-4 animate-spin"
                        aria-hidden="true"
                      />
                      Thinking…
                    </span>
                  </template>
                  <MessageContent
                    v-else
                    :message-id="message.id"
                    :text="message.role === 'user' ? message.parts[0]?.text : undefined"
                    :missing-prompt="message.metadata?.missingPrompt"
                    :blocks="message.metadata?.blocks"
                    :artifacts="current.artifacts"
                    :completion="message.metadata?.completion"
                    :streaming="status !== 'ready' && message.id === messages.at(-1)?.id"
                    :history-loading="current.loading || current.historyLoading"
                    @retry-history="chat.retryHistory(current)"
                    @open-artifact="openArtifact"
                  />
                </template>
              </UChatMessage>
            </template>

            <template #footer>
              <h2
                v-if="showWelcome"
                class="mb-6 text-center text-3xl font-semibold text-highlighted"
              >
                How can I help you today?
              </h2>
              <ChatPrompt
                v-model="prompt"
                :readonly="!!current.pending"
                :status="status"
                :accepted="!!current.live?.accepted"
                :disabled="promptDisabled"
                :starting="current.starting"
                :stopping="stopping"
                :reconnecting="current.reconnecting"
                :error="current.streamError || current.error || current.live?.failure"
                :recovery="recovery"
                @send="send"
                @stop="chat.stop(current)"
                @reconnect="chat.connect(current)"
              />
            </template>
          </UChatMessages>
        </div>
      </template>
    </UDashboardPanel>

    <ArtifactExplorer
      :conversation-key="current.key"
      :open="!!current.id && explorerOpen && !mobile"
      :turns="orderedTurns"
      :live-id="current.live?.id"
      :artifacts="current.artifacts"
      @close="closeExplorer"
      @navigate="goToRequest"
      @open-artifact="openArtifact"
    />

    <ArtifactViewer
      :open="artifactOpen"
      :artifact-ref="artifactSelection?.ref"
      :tool-name="artifactSelection?.toolName"
      :request-number="artifactRequestNumber"
      :artifact="artifactSelection ? current.artifacts.get(artifactSelection.ref) : undefined"
      :loading="!!artifactSelection && current.artifactRequests.has(artifactSelection.ref)"
      :can-retry="canRetryArtifact"
      :artifacts="current.artifacts"
      :artifact-requests="current.artifactRequests"
      @close="artifactOpen = false"
      @closed="finishArtifactClose"
      @retry="artifactSelection && chat.loadArtifact(current, artifactSelection.ref)"
      @load-source="
        (ref) => artifactSelection && chat.loadArtifact(current, ref, artifactSelection.ref)
      "
    />
  </UDashboardGroup>
</template>
