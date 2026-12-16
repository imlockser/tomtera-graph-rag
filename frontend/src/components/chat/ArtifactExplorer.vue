<script setup lang="ts">
import { computed, nextTick, onMounted, ref, useTemplateRef, watch } from 'vue'
import type { Artifact } from '@/chat/api'
import type { ChatTurn } from '@/chat/events'
import { getToolMeta } from '@/chat/tool-meta'

const props = defineProps<{
  open: boolean
  embedded?: boolean
  conversationKey?: string
  turns: ChatTurn[]
  liveId?: string
  artifacts: ReadonlyMap<string, Artifact>
}>()
const emit = defineEmits<{
  close: []
  navigate: [messageId: string]
  openArtifact: [ref: string, toolName: string, event: MouseEvent]
}>()

const viewport = useTemplateRef<HTMLDivElement>('viewport')
const mounted = ref(false)
onMounted(() => {
  // Resolve the initial width before applying the existing open transition.
  if (!props.embedded && props.open) viewport.value?.getBoundingClientRect()
  mounted.value = true
})
const icons = {
  table: 'i-lucide-table',
  chart: 'i-lucide-chart-no-axes-column',
  document: 'i-lucide-file-text',
  unknown: 'i-lucide-braces',
}

function artifactIcon(ref: string) {
  const kind = props.artifacts.get(ref)?.kind
  return kind ? icons[kind] : 'i-lucide-file'
}

const groups = computed(() => {
  const seen = new Set<string>()
  return props.turns.flatMap((turn, index) => {
    if (!turn.completion && turn.id !== props.liveId) return []
    const items = turn.blocks.flatMap((block) => {
      if (block.type !== 'tool' || block.is_error !== false || block.result === null) return []
      const ref = block.artifact_ref
      if (!ref || seen.has(ref)) return []
      seen.add(ref)
      return [{ ref, toolName: block.name }]
    })
    return items.length ? [{ messageId: `${turn.id}-user`, number: index + 1, items }] : []
  })
})

const refs = computed(
  () => new Set(groups.value.flatMap((group) => group.items.map(({ ref }) => ref))),
)
let hasOpened = false

watch(
  [() => props.open, refs, () => props.conversationKey],
  async ([open, currentRefs, key], [wasOpen, previousRefs, previousKey], onCleanup) => {
    if (key !== previousKey) hasOpened = false
    if (!open) return
    const body = viewport.value
    if (hasOpened) {
      if (!wasOpen || !body || ![...currentRefs].some((ref) => !previousRefs?.has(ref))) return
      if (body.scrollHeight - body.scrollTop - body.clientHeight > 48) return
    }

    let cancelled = false
    onCleanup(() => {
      cancelled = true
    })
    await nextTick()
    if (cancelled || !props.open || !viewport.value?.getClientRects().length) return
    viewport.value.scrollTop = viewport.value.scrollHeight
    hasOpened = true
  },
  { immediate: true },
)
</script>

<template>
  <UDashboardPanel
    :id="embedded ? 'artifacts-mobile' : 'artifacts'"
    :role="embedded ? undefined : 'complementary'"
    :aria-labelledby="embedded ? undefined : 'artifact-explorer-title'"
    :inert="!embedded && !open"
    :class="[
      embedded
        ? 'min-h-0'
        : 'hidden h-full min-h-0 flex-none overflow-clip bg-muted/40 [--artifact-explorer-width:min(42vw,var(--nova-sidebar-width))] lg:flex motion-safe:transition-[width] motion-safe:duration-200',
      !embedded && (open && mounted ? 'w-(--artifact-explorer-width)' : 'w-0'),
    ]"
    :ui="{
      body: embedded
        ? 'min-h-0 gap-0 overflow-hidden p-0 sm:p-0'
        : 'min-h-0 w-(--artifact-explorer-width) gap-0 overflow-hidden px-2 py-2 sm:px-4 sm:py-2',
    }"
  >
    <template v-if="!embedded" #header>
      <UDashboardNavbar
        :toggle="false"
        class="w-(--artifact-explorer-width)"
        :ui="{ root: 'gap-1 border-b-0 px-2 sm:px-4' }"
      >
        <template #left>
          <h2
            id="artifact-explorer-title"
            class="truncate text-xl font-semibold tracking-tight text-highlighted"
          >
            Artifacts
          </h2>
        </template>
        <template #right>
          <UTooltip text="Close artifacts">
            <UButton
              id="artifact-explorer-close"
              icon="i-lucide-x"
              aria-label="Close artifacts"
              aria-controls="artifact-explorer"
              aria-expanded="true"
              color="neutral"
              variant="ghost"
              square
              @click="emit('close')"
            />
          </UTooltip>
        </template>
      </UDashboardNavbar>
    </template>

    <template #body>
      <div
        :id="embedded ? undefined : 'artifact-explorer'"
        :key="conversationKey"
        ref="viewport"
        class="min-h-0 flex-1 overflow-y-auto overscroll-contain lg:-me-4 lg:pe-4"
      >
        <div v-if="!groups.length" class="mt-6 flex flex-col items-center gap-2 text-sm text-muted">
          <UIcon name="i-lucide-layers" class="size-5" aria-hidden="true" />
          <p>No artifacts yet</p>
        </div>
        <ul v-else class="space-y-4">
          <li v-for="group in groups" :key="group.messageId" class="relative">
            <UCollapsible default-open>
              <template #default="{ open: expanded }">
                <UButton
                  :label="`Request ${group.number}`"
                  :icon="expanded ? 'i-lucide-chevron-down' : 'i-lucide-chevron-right'"
                  color="neutral"
                  variant="link"
                  size="lg"
                  block
                  class="justify-start gap-1.5 pe-8 font-medium text-default hover:text-highlighted"
                  :ui="{ label: 'truncate' }"
                />
              </template>

              <template #content>
                <ul class="mt-1 space-y-0.5 sm:ms-4">
                  <li v-for="item in group.items" :key="item.ref">
                    <UButton
                      :icon="artifactIcon(item.ref)"
                      :title="getToolMeta(item.toolName).label"
                      color="neutral"
                      variant="link"
                      size="lg"
                      block
                      aria-haspopup="dialog"
                      class="min-w-0 justify-start gap-1.5 px-2 font-normal text-muted hover:text-highlighted"
                      @click="emit('openArtifact', item.ref, item.toolName, $event)"
                    >
                      <span class="min-w-0 flex-1 truncate text-start">
                        {{ getToolMeta(item.toolName).label }}
                      </span>
                      <span class="shrink-0 text-xs text-muted">
                        {{ item.ref.split('_')[1]?.toUpperCase() }}
                      </span>
                    </UButton>
                  </li>
                </ul>
              </template>
            </UCollapsible>
            <UTooltip :text="`Go to request ${group.number}`">
              <UButton
                icon="i-lucide-arrow-up-right"
                :aria-label="`Go to request ${group.number}`"
                color="primary"
                variant="link"
                size="sm"
                square
                class="absolute end-0 top-1"
                @click="emit('navigate', group.messageId)"
              />
            </UTooltip>
          </li>
        </ul>
      </div>
    </template>
  </UDashboardPanel>
</template>
