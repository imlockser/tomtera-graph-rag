<script setup lang="ts">
import { AnnotationMode, getDocument, GlobalWorkerOptions } from 'pdfjs-dist'
import type { PDFDocumentProxy, PDFPageProxy, RenderTask } from 'pdfjs-dist'
import workerUrl from 'pdfjs-dist/build/pdf.worker.min.mjs?url'
import {
  computed,
  nextTick,
  onBeforeUnmount,
  onMounted,
  ref,
  shallowRef,
  useTemplateRef,
  watch,
} from 'vue'
import { api } from '@/chat/api'

const props = defineProps<{
  documentId: string
  title: string
  initialPage: number
  locations: { page: number; bbox: [number, number, number, number] }[]
}>()
const emit = defineEmits<{ close: [] }>()

GlobalWorkerOptions.workerSrc = workerUrl
const assets = `${import.meta.env.BASE_URL}${import.meta.env.DEV ? 'node_modules/pdfjs-dist' : 'pdfjs'}`

const back = useTemplateRef<{ $el: HTMLElement }>('back')
const canvas = useTemplateRef<HTMLCanvasElement>('canvas')
const viewport = useTemplateRef<HTMLDivElement>('viewport')
const document = shallowRef<PDFDocumentProxy>()
const pageNumber = ref(props.initialPage)
const error = ref('')
const ready = ref(false)
const boxes = computed(() => props.locations.filter(({ page }) => page === pageNumber.value))
let loading: ReturnType<typeof getDocument> | undefined

onMounted(async () => {
  back.value?.$el.focus()
  try {
    loading = getDocument({
      url: api.documentUrl(props.documentId),
      cMapUrl: `${assets}/cmaps/`,
      standardFontDataUrl: `${assets}/standard_fonts/`,
      wasmUrl: `${assets}/wasm/`,
      iccUrl: `${assets}/iccs/`,
      disableStream: true,
      disableAutoFetch: true,
    })
    document.value = await loading.promise
  } catch {
    if (!loading?.destroyed) error.value = 'Could not open this PDF.'
  }
})

onBeforeUnmount(() => {
  void loading?.destroy().catch(() => undefined)
})

watch([document, pageNumber], async ([pdf, number], _, onCleanup) => {
  if (!pdf) return
  let cancelled = false
  let page: PDFPageProxy | undefined
  let task: RenderTask | undefined
  onCleanup(() => {
    cancelled = true
    task?.cancel()
  })
  ready.value = false
  error.value = ''
  try {
    page = await pdf.getPage(number)
    const target = canvas.value
    if (cancelled || !target) return

    const size = page.getViewport({ scale: 1 })
    const view = page.getViewport({ scale: 1600 / Math.max(size.width, size.height) })
    target.width = Math.ceil(view.width)
    target.height = Math.ceil(view.height)
    task = page.render({ canvas: target, viewport: view, annotationMode: AnnotationMode.DISABLE })
    await task.promise
    if (cancelled) return
    ready.value = true

    await nextTick()
    const first = boxes.value[0]
    if (!cancelled && viewport.value) {
      viewport.value.scrollTop = first ? Math.max(0, target.clientHeight * first.bbox[1] - 16) : 0
    }
  } catch {
    if (!cancelled) error.value = 'Could not render this page.'
  } finally {
    page?.cleanup()
  }
})
</script>

<template>
  <section class="space-y-3" :aria-label="title">
    <div class="flex flex-wrap items-center justify-between gap-2">
      <UButton
        ref="back"
        label="Back to results"
        icon="i-lucide-arrow-left"
        color="neutral"
        @click="emit('close')"
      />
      <div v-if="document" class="flex items-center gap-2">
        <UButton
          aria-label="Previous page"
          icon="i-lucide-chevron-left"
          color="neutral"
          :disabled="pageNumber <= 1"
          @click="pageNumber--"
        />
        <span class="text-sm text-muted" aria-live="polite">
          Page {{ pageNumber }} of {{ document.numPages }}
        </span>
        <UButton
          aria-label="Next page"
          icon="i-lucide-chevron-right"
          color="neutral"
          :disabled="pageNumber >= document.numPages"
          @click="pageNumber++"
        />
      </div>
    </div>
    <h3 class="font-semibold wrap-anywhere">{{ title }}</h3>
    <UAlert v-if="error" role="alert" color="error" variant="soft" :description="error" />
    <p v-else-if="!ready" role="status" class="text-sm text-muted">Loading PDF page…</p>
    <div
      ref="viewport"
      v-show="ready"
      class="max-h-[65dvh] overflow-auto rounded-md border border-default"
    >
      <div class="relative">
        <canvas
          ref="canvas"
          class="block h-auto w-full bg-white"
          role="img"
          :aria-label="`PDF page ${pageNumber}`"
        />
        <div
          v-for="({ bbox: [left, top, right, bottom] }, index) in boxes"
          :key="index"
          aria-hidden="true"
          class="pointer-events-none absolute bg-amber-400/30 ring-1 ring-amber-600/70"
          :style="{
            left: `${left * 100}%`,
            top: `${top * 100}%`,
            width: `${(right - left) * 100}%`,
            height: `${(bottom - top) * 100}%`,
          }"
        />
      </div>
    </div>
  </section>
</template>
