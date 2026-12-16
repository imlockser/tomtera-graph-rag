<script setup lang="ts">
import { computed, defineAsyncComponent, nextTick, shallowRef, watch } from 'vue'
import { record } from '@/chat/events'

const props = defineProps<{ data: Record<string, unknown> }>()
const PdfViewer = defineAsyncComponent(() => import('./PdfViewer.vue'))

interface Location {
  page: number
  bbox: [number, number, number, number]
}

interface Chunk {
  text: string
  score: number
  provenance: {
    document_id: string
    document_title: string
    locations: Location[]
  }
}

function isLocation(value: unknown): value is Location {
  const location = record(value)
  if (!location) return false
  const { page, bbox }: { page?: unknown; bbox?: unknown } = location
  return (
    typeof page === 'number' &&
    Number.isSafeInteger(page) &&
    page > 0 &&
    Array.isArray(bbox) &&
    bbox.length === 4 &&
    bbox.every((n: unknown) => typeof n === 'number' && n >= 0 && n <= 1) &&
    bbox[0] <= bbox[2] &&
    bbox[1] <= bbox[3]
  )
}

function isChunk(value: unknown): value is Chunk {
  const chunk = record(value)
  const provenance = record(chunk?.provenance)
  return (
    !!chunk &&
    typeof chunk.text === 'string' &&
    typeof chunk.score === 'number' &&
    Number.isFinite(chunk.score) &&
    !!provenance &&
    typeof provenance.document_id === 'string' &&
    /^[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}$/i.test(provenance.document_id) &&
    typeof provenance.document_title === 'string' &&
    Array.isArray(provenance.locations) &&
    provenance.locations.every(isLocation)
  )
}

function pages(chunk: Chunk) {
  return [...new Set(chunk.provenance.locations.map(({ page }) => page))].sort((a, b) => a - b)
}

const documents = computed(() => {
  const { chunks } = props.data
  if (!Array.isArray(chunks) || !chunks.every(isChunk)) return
  const groups = new Map<string, Chunk[]>()
  for (const chunk of chunks) {
    const id = chunk.provenance.document_id
    const group = groups.get(id)
    if (group) group.push(chunk)
    else groups.set(id, [chunk])
  }
  return groups
})
const selection = shallowRef<{ chunk: Chunk; page: number }>()
let opener: HTMLElement | null = null

function open(chunk: Chunk, page: number, event: MouseEvent) {
  opener = event.currentTarget instanceof HTMLElement ? event.currentTarget : null
  selection.value = { chunk, page }
}

async function close() {
  selection.value = undefined
  await nextTick()
  opener?.focus()
}

watch(() => props.data, close)
</script>

<template>
  <div class="w-[min(760px,80vw)]">
    <PdfViewer
      v-if="selection"
      :document-id="selection.chunk.provenance.document_id"
      :title="selection.chunk.provenance.document_title"
      :locations="selection.chunk.provenance.locations"
      :initial-page="selection.page"
      @close="close"
    />
    <UAlert
      v-if="!documents"
      role="alert"
      color="error"
      variant="soft"
      description="Invalid document search results."
    />
    <p v-else-if="!documents.size" class="text-sm text-muted">No matching documents.</p>
    <ul v-else v-show="!selection" class="space-y-5">
      <li v-for="[id, chunks] in documents" :key="id" class="space-y-2">
        <h3 class="font-semibold wrap-anywhere">{{ chunks[0]?.provenance.document_title }}</h3>
        <ul class="divide-y divide-default rounded-md border border-default">
          <li v-for="(chunk, index) in chunks" :key="index" class="space-y-2 p-3">
            <div class="flex flex-wrap items-center gap-2">
              <UButton
                v-for="page in pages(chunk)"
                :key="page"
                :label="`Page ${page}`"
                :aria-label="`Open PDF page ${page}`"
                icon="i-lucide-file-text"
                size="xs"
                @click="open(chunk, page, $event)"
              />
              <UButton
                v-if="!chunk.provenance.locations.length"
                label="Open PDF"
                icon="i-lucide-file-text"
                size="xs"
                @click="open(chunk, 1, $event)"
              />
              <span class="text-xs text-muted">Score {{ chunk.score.toFixed(2) }}</span>
            </div>
            <p class="text-sm wrap-anywhere whitespace-pre-wrap">{{ chunk.text }}</p>
          </li>
        </ul>
      </li>
    </ul>
  </div>
</template>
