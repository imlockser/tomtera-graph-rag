<script setup lang="ts">
import { computed, onBeforeUnmount, ref, shallowRef, useTemplateRef, watch } from 'vue'
import UPopover from '@nuxt/ui/components/Popover.vue'
import USeparator from '@nuxt/ui/components/Separator.vue'
import type { RunCompletion } from '@/chat/events'

const props = defineProps<{
  completion: RunCompletion
  response: string
}>()

const compact = new Intl.NumberFormat('en', { notation: 'compact' })
const full = new Intl.NumberFormat('en')
const summary = computed(() => {
  const { rounds, usage, duration_sec } = props.completion
  const parts = [`${rounds} ${rounds === 1 ? 'round' : 'rounds'}`]
  if (usage) parts.push(`${compact.format(usage.total_tokens).toLowerCase()} tokens`)
  parts.push(`${duration_sec.toFixed(1)}s`)
  return parts.join(' · ')
})
const root = useTemplateRef<HTMLElement>('root')
const copied = ref(false)
let copyTimer: ReturnType<typeof setTimeout> | undefined
const open = ref(false)
const collisionBoundary = shallowRef<Element>()
const collisionPadding = ref({ top: 8, right: 8, bottom: 8, left: 8 })

async function copyResponse() {
  try {
    await navigator.clipboard.writeText(props.response)
  } catch {
    return
  }
  copied.value = true
  clearTimeout(copyTimer)
  copyTimer = setTimeout(() => (copied.value = false), 1500)
}

onBeforeUnmount(() => clearTimeout(copyTimer))

watch(
  open,
  (isOpen, _, onCleanup) => {
    if (!isOpen) return

    const scroll = root.value?.closest('[role="main"] > [data-slot="body"]')
    if (!scroll) return

    const navbar = scroll.parentElement?.querySelector('[data-chat-navbar]')
    const composer = root.value
      ?.closest('[role="log"]')
      ?.querySelector(':scope > [data-slot="footer"]')

    function measurePadding() {
      if (!scroll) return
      const { top, bottom } = scroll.getBoundingClientRect()
      collisionPadding.value = {
        top: 8 + Math.max(0, (navbar?.getBoundingClientRect().bottom ?? top) - top),
        right: 8,
        bottom: 8 + Math.max(0, bottom - (composer?.getBoundingClientRect().top ?? bottom)),
        left: 8,
      }
    }

    collisionBoundary.value = scroll
    measurePadding()

    const closeOnScroll = () => {
      open.value = false
    }
    scroll.addEventListener('scroll', closeOnScroll, { passive: true })
    const observer = new ResizeObserver(measurePadding)
    observer.observe(scroll)
    if (navbar) observer.observe(navbar)
    if (composer) observer.observe(composer)

    onCleanup(() => {
      scroll.removeEventListener('scroll', closeOnScroll)
      observer.disconnect()
    })
  },
  { flush: 'sync' },
)
</script>

<template>
  <div ref="root" class="mt-3 flex min-w-0 flex-wrap items-center gap-2">
    <UTooltip v-if="response" text="Copy response">
      <UButton
        :icon="copied ? 'i-lucide-copy-check' : 'i-lucide-copy'"
        aria-label="Copy response"
        color="neutral"
        variant="ghost"
        size="sm"
        square
        class="shrink-0 text-muted"
        @click="copyResponse"
      />
    </UTooltip>

    <UPopover
      v-model:open="open"
      :reference="root ?? undefined"
      :content="{
        side: 'top',
        align: 'start',
        sideOffset: 8,
        avoidCollisions: true,
        prioritizePosition: true,
        collisionBoundary,
        collisionPadding,
        hideWhenDetached: true,
      }"
      :ui="{
        content:
          'max-h-[max(0px,var(--reka-popover-content-available-height,0px))] w-64 max-w-(--reka-popover-content-available-width) overflow-y-auto',
      }"
    >
      <UButton
        color="neutral"
        variant="ghost"
        size="sm"
        trailing-icon="i-lucide-info"
        class="h-7 max-w-full text-sm leading-4 text-muted tabular-nums"
      >
        {{ summary }}
      </UButton>

      <template #content>
        <div class="space-y-3 p-4 text-sm tabular-nums">
          <p class="font-semibold text-highlighted">Execution details</p>
          <dl class="grid grid-cols-[1fr_auto] gap-x-3 gap-y-2">
            <dt class="text-muted">Duration</dt>
            <dd class="text-end">{{ completion.duration_sec.toFixed(2) }} s</dd>
            <dt class="text-muted">LLM rounds</dt>
            <dd class="text-end">{{ full.format(completion.rounds) }}</dd>
          </dl>

          <template v-if="completion.usage">
            <USeparator />
            <p class="font-medium text-highlighted">Token usage</p>
            <dl class="grid grid-cols-[1fr_auto] gap-x-3 gap-y-2">
              <dt class="text-muted">Input tokens</dt>
              <dd class="text-end">{{ full.format(completion.usage.input_tokens) }}</dd>
              <dt class="text-muted">Output tokens</dt>
              <dd class="text-end">{{ full.format(completion.usage.output_tokens) }}</dd>
              <dt class="text-muted">Cached tokens</dt>
              <dd class="text-end">
                {{
                  completion.usage.cached_tokens === null
                    ? '—'
                    : full.format(completion.usage.cached_tokens)
                }}
              </dd>
            </dl>
            <USeparator />
            <dl class="grid grid-cols-[1fr_auto] gap-x-3">
              <dt class="font-medium">Total tokens</dt>
              <dd class="text-end font-medium">{{ full.format(completion.usage.total_tokens) }}</dd>
            </dl>
          </template>
        </div>
      </template>
    </UPopover>
  </div>
</template>
