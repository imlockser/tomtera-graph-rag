<script setup lang="ts">
import { ref, shallowRef, toRaw, useTemplateRef, watch } from 'vue'
import { useColorMode } from '@nuxt/ui/runtime/vue/stubs/base.js'
import { Error as VegaError, View, logger, type Loader } from 'vega'
import embed, { type Result } from 'vega-embed'
import type { Config, TopLevelSpec } from 'vega-lite'
import { record } from '@/chat/events'

const props = defineProps<{
  spec: Record<string, unknown>
  rows: Record<string, unknown>[]
  inline?: boolean
}>()

type Size = {
  width: number
  height: number
}

type Grid = {
  columns: number
  rows: number
}

const aspectRatio = 16 / 10
const minPlotHeight = 240
const concatKeys = ['vconcat', 'hconcat', 'concat']

const colorMode = useColorMode()
const container = useTemplateRef<HTMLDivElement>('container')

const available = shallowRef<Size>()
const error = ref('')
const rendering = ref(false)

const tooltip = shallowRef<{
  text: string
  x: number
  y: number
  alignEnd: boolean
}>()

function isPlot(spec: Record<string, unknown>) {
  const encoding = record(spec.encoding)

  return (
    ('mark' in spec || 'layer' in spec) &&
    !['facet', 'row', 'column'].some((key) => encoding && key in encoding)
  )
}

function columnCount(spec: Record<string, unknown>, count: number) {
  const value = spec.columns ?? record(spec.config)?.columns

  if (typeof value !== 'number' || !Number.isFinite(value) || value <= 0) {
    return count
  }

  return Math.max(1, Math.min(count, Math.floor(value)))
}

function gridShape(spec: Record<string, unknown>): Grid | undefined {
  if (isPlot(spec)) {
    return { columns: 1, rows: 1 }
  }

  for (const key of concatKeys) {
    const children = spec[key]

    if (!Array.isArray(children)) continue

    if (
      !children.length ||
      !children.every((value: unknown) => {
        const child = record(value)
        return child && isPlot(child)
      })
    ) {
      return undefined
    }

    const count = children.length
    const columns = key === 'vconcat' ? 1 : key === 'hconcat' ? count : columnCount(spec, count)

    return {
      columns,
      rows: Math.ceil(count / columns),
    }
  }

  const child = record(spec.spec)

  if (!child || !isPlot(child)) return undefined

  if (Array.isArray(spec.repeat) && spec.repeat.length) {
    const columns = columnCount(spec, spec.repeat.length)

    return {
      columns,
      rows: Math.ceil(spec.repeat.length / columns),
    }
  }

  const repeat = record(spec.repeat)

  if (repeat) {
    return {
      columns: Array.isArray(repeat.column) ? Math.max(1, repeat.column.length) : 1,
      rows: Array.isArray(repeat.row) ? Math.max(1, repeat.row.length) : 1,
    }
  }

  // Data-dependent facets and nested compositions retain native layout.
  return undefined
}

function fitHeight(space: Size, grid: Grid, extra: Size) {
  const byWidth = (space.width - extra.width) / (grid.columns * aspectRatio)

  const byHeight = (space.height - extra.height) / grid.rows

  const height = Math.min(byWidth, byHeight)

  // Multiples of five preserve the exact 8:5 ratio in integer pixels.
  return Math.max(minPlotHeight, Math.floor(height / 5) * 5)
}

function estimateHeight(space: Size, grid: Grid) {
  return fitHeight(space, grid, {
    width: 64 * grid.columns + 20 * (grid.columns - 1) + 10,
    height: 48 * grid.rows + 20 * (grid.rows - 1) + 10,
  })
}

function applyPlotSize(
  spec: Record<string, unknown>,
  width: number,
  height: number,
  insideLayer = false,
) {
  delete spec.width
  delete spec.height
  delete spec.autosize

  const config = record(spec.config)

  if (config) {
    delete config.autosize

    const view = record(config.view)

    if (view) {
      delete view.continuousWidth
      delete view.continuousHeight
      delete view.discreteWidth
      delete view.discreteHeight
      delete view.step
    }
  }

  if (!insideLayer && ('mark' in spec || 'layer' in spec)) {
    spec.width = width
    spec.height = height
  }

  const child = record(spec.spec)

  if (child) {
    applyPlotSize(child, width, height)
  }

  for (const key of ['layer', ...concatKeys]) {
    const children = spec[key]

    if (!Array.isArray(children)) continue

    for (const value of children) {
      const view = record(value)

      if (view) {
        applyPlotSize(view, width, height, key === 'layer')
      }
    }
  }
}

function px(value: string) {
  return Number.parseFloat(value) || 0
}

function insets(element: HTMLElement): Size {
  const styles = getComputedStyle(element)

  const horizontalBorder = px(styles.borderLeftWidth) + px(styles.borderRightWidth)

  const verticalBorder = px(styles.borderTopWidth) + px(styles.borderBottomWidth)

  const scrollbarWidth = Math.max(0, element.offsetWidth - element.clientWidth - horizontalBorder)

  const scrollbarHeight = Math.max(0, element.offsetHeight - element.clientHeight - verticalBorder)

  return {
    width: px(styles.paddingLeft) + px(styles.paddingRight) + horizontalBorder + scrollbarWidth,

    height: px(styles.paddingTop) + px(styles.paddingBottom) + verticalBorder + scrollbarHeight,
  }
}

function readSpace(root: HTMLElement, inline: boolean): Size | undefined {
  if (inline) {
    const frame = root.closest<HTMLElement>('[data-chart-frame]')
    const scroll = root.closest<HTMLElement>('[data-chart-scroll]')

    if (!frame || !scroll || !frame.clientWidth) return undefined

    const padding = insets(scroll)
    const caption = scroll.querySelector<HTMLElement>('[data-chart-caption]')

    let captionHeight = 0

    if (caption) {
      const styles = getComputedStyle(caption)

      captionHeight = caption.offsetHeight + px(styles.marginTop) + px(styles.marginBottom)
    }

    const maxHeight = px(getComputedStyle(scroll).maxHeight) || 680

    return {
      width: Math.max(1, Math.floor(frame.clientWidth - padding.width)),
      height: Math.max(1, Math.floor(maxHeight - padding.height - captionHeight)),
    }
  }

  const body = root.closest<HTMLElement>('.chart-modal-body')
  const dialog = body?.closest<HTMLElement>('[role="dialog"]')

  if (!body || !dialog) return undefined

  const styles = getComputedStyle(dialog)

  const maxWidth =
    px(styles.maxWidth) || Math.min(1120, document.documentElement.clientWidth * 0.95)

  const maxHeight = px(styles.maxHeight) || Math.min(780, window.innerHeight * 0.9)

  const dialogInsets = insets(dialog)
  const bodyInsets = insets(body)

  // Header and dialog chrome remain outside the scrollable chart area.
  const chromeHeight = Math.max(0, dialog.offsetHeight - body.offsetHeight)

  return {
    width: Math.max(1, Math.floor(maxWidth - dialogInsets.width - bodyInsets.width)),
    height: Math.max(1, Math.floor(maxHeight - chromeHeight - bodyInsets.height)),
  }
}

watch(
  [container, () => props.inline],
  ([root, inline], _, onCleanup) => {
    available.value = undefined

    if (!root) return

    let timer: ReturnType<typeof setTimeout> | undefined

    const update = () => {
      const next = readSpace(root, !!inline)

      if (!next) return

      if (available.value?.width === next.width && available.value?.height === next.height) {
        return
      }

      available.value = next
    }

    const schedule = () => {
      clearTimeout(timer)
      timer = setTimeout(update, 120)
    }

    const frame = inline ? root.closest<HTMLElement>('[data-chart-frame]') : null

    let frameWidth = frame?.clientWidth

    const observer = frame
      ? new ResizeObserver(() => {
          const width = frame.clientWidth

          if (width === frameWidth) return

          frameWidth = width
          schedule()
        })
      : undefined

    if (frame) observer?.observe(frame)

    window.addEventListener('resize', schedule)

    onCleanup(() => {
      observer?.disconnect()
      window.removeEventListener('resize', schedule)
      clearTimeout(timer)
    })

    update()
  },
  { immediate: true, flush: 'post' },
)

async function blockResource(): Promise<never> {
  throw new Error('Chart resources and navigation are disabled.')
}

const loader: Loader = {
  load: blockResource,
  sanitize: blockResource,
  http: blockResource,
  file: blockResource,
}

function checkDataSources(spec: Record<string, unknown>) {
  if ('data' in spec || 'datasets' in spec) {
    throw new Error('The chart must use its source table as its only data source.')
  }

  if (Array.isArray(spec.transform)) {
    for (const transform of spec.transform) {
      const source = record(record(transform)?.from)

      if (source && 'data' in source) {
        throw new Error('Chart transforms cannot use a second data source.')
      }
    }
  }

  for (const params of [spec.params, record(spec.config)?.params]) {
    if (!Array.isArray(params)) continue

    for (const param of params) {
      const binding = record(record(param)?.bind)

      if (
        binding &&
        Object.keys(binding).some((key) =>
          /^(?:element|src|srcset|form|formaction|style|on.*)$/i.test(key),
        )
      ) {
        throw new Error('Chart inputs cannot reference external elements or resources.')
      }
    }
  }

  const child = record(spec.spec)

  if (child) checkDataSources(child)

  for (const key of ['layer', ...concatKeys]) {
    const children = spec[key]

    if (!Array.isArray(children)) continue

    for (const value of children) {
      const view = record(value)

      if (view) checkDataSources(view)
    }
  }
}

function themeConfig(element: HTMLElement, width: number, height: number): Config {
  const styles = getComputedStyle(element)

  const canvas = document.createElement('canvas')
  canvas.width = canvas.height = 1

  const context = canvas.getContext('2d', {
    willReadFrequently: true,
  })

  if (!context) {
    throw new Error('Could not resolve chart colors.')
  }

  const color = (token: string) => {
    const paint = styles.getPropertyValue(token).trim() || styles.color

    context.clearRect(0, 0, 1, 1)
    context.fillStyle = 'transparent'
    context.fillStyle = paint
    context.fillRect(0, 0, 1, 1)

    const [r, g, b, a = 255] = context.getImageData(0, 0, 1, 1).data

    return `rgba(${r}, ${g}, ${b}, ${a / 255})`
  }

  const primary = color('--ui-primary')
  const text = color('--ui-text')
  const title = color('--ui-text-highlighted')
  const muted = color('--ui-text-muted')
  const border = color('--ui-border')

  const category = [1, 2, 3, 4, 5, 6].map((index) => color(`--ui-chart-${index}`))

  return {
    background: 'transparent',
    font: styles.fontFamily,
    mark: { color: primary },
    range: { category },

    axis: {
      labelColor: text,
      titleColor: title,
      gridColor: border,
      domainColor: border,
      tickColor: border,
    },

    legend: {
      labelColor: text,
      titleColor: title,
    },

    title: {
      color: title,
      subtitleColor: muted,
    },

    header: {
      labelColor: text,
      titleColor: title,
    },

    view: {
      stroke: border,
      continuousWidth: width,
      discreteWidth: width,
      continuousHeight: height,
      discreteHeight: height,
    },
  }
}

watch(
  [
    container,
    () => props.spec,
    () => props.rows,
    () => colorMode.value,
    () => props.inline,
    available,
  ],
  async ([root, spec, rows, , inline, space], _, onCleanup) => {
    if (!root || !space) return

    error.value = ''
    tooltip.value = undefined

    try {
      checkDataSources(spec)
    } catch (reason) {
      error.value = reason instanceof Error ? reason.message : 'Invalid chart specification.'

      return
    }

    rendering.value = true

    const grid = gridShape(spec)

    let height = grid ? estimateHeight(space, grid) : minPlotHeight

    let stale = false
    let host: HTMLDivElement | undefined
    let result: Result | undefined
    let view: View | undefined

    function dispose() {
      if (result) {
        result.finalize()
      } else {
        view?.finalize()
      }

      result = undefined
      view = undefined

      host?.remove()
      host = undefined
    }

    onCleanup(() => {
      stale = true

      host?.remove()

      if (result) dispose()

      tooltip.value = undefined
      rendering.value = false
    })

    try {
      // First render estimates the size; the second accounts for real guides.
      for (let pass = 0; pass < 2; pass++) {
        if (stale) return

        const width = Math.round(height * aspectRatio)

        const ownedSpec = structuredClone(toRaw(spec))

        delete ownedSpec.usermeta
        delete ownedSpec.$schema

        ownedSpec.data = {
          values: structuredClone(toRaw(rows)),
        }

        applyPlotSize(ownedSpec, width, height)

        ownedSpec.autosize = {
          type: 'pad',
          contains: 'content',
        }

        const target = document.createElement('div')
        target.className = 'w-max'

        host = target
        root.appendChild(target)

        result = await embed(target, ownedSpec as unknown as TopLevelSpec, {
          mode: 'vega-lite',
          renderer: 'svg',
          actions: false,
          defaultStyle: false,
          ast: true,
          loader,
          config: themeConfig(root, width, height),

          logger: logger(VegaError, undefined, () => {
            if (!stale) {
              error.value = 'Could not render the chart.'
            }
          }),

          viewClass: class extends View {
            constructor(...args: ConstructorParameters<typeof View>) {
              if (stale) {
                throw new Error('Chart rendering was discarded.')
              }

              super(...args)
              // eslint-disable-next-line @typescript-eslint/no-this-alias -- Retain the View for cleanup if embed fails.
              view = this
            }
          },

          tooltip: (_handler, event, _item, value: unknown) => {
            if (stale || error.value) return

            if (value == null || value === '') {
              tooltip.value = undefined
              return
            }

            let text: string

            try {
              text = typeof value === 'string' ? value : (JSON.stringify(value, null, 2) ?? '')
            } catch {
              tooltip.value = undefined
              return
            }

            const bounds = root.getBoundingClientRect()
            const alignEnd = event.clientX + 260 > window.innerWidth

            tooltip.value = {
              text,
              x: event.clientX - bounds.left + (alignEnd ? -12 : 12),
              y: event.clientY - bounds.top + 12,
              alignEnd,
            }
          },
        })

        if (stale || error.value) {
          dispose()
          return
        }

        if (!grid || pass === 1) break

        const svg = target.querySelector('svg')

        const svgWidth = Number(svg?.getAttribute('width'))
        const svgHeight = Number(svg?.getAttribute('height'))

        const renderedWidth = Math.max(target.offsetWidth, Number.isFinite(svgWidth) ? svgWidth : 0)

        const renderedHeight = Math.max(
          target.offsetHeight,
          Number.isFinite(svgHeight) ? svgHeight : 0,
        )

        if (!renderedWidth || !renderedHeight) break

        const extra = {
          width: Math.max(0, renderedWidth - width * grid.columns),
          height: Math.max(0, renderedHeight - height * grid.rows),
        }

        const nextHeight = fitHeight(readSpace(root, !!inline) ?? space, grid, extra)

        if (nextHeight === height) break

        height = nextHeight

        dispose()
        tooltip.value = undefined
      }
    } catch {
      const message = view ? 'Could not render the chart.' : 'Could not compile the chart.'

      dispose()

      if (!stale) {
        error.value = message
      }
    } finally {
      if (!stale) {
        rendering.value = false
      }
    }
  },
  { immediate: true, flush: 'post' },
)
</script>

<template>
  <div
    class="relative mx-auto min-w-0"
    :class="error ? 'max-w-full' : 'w-max'"
    @pointerleave="tooltip = undefined"
  >
    <div v-show="!error" ref="container" />

    <UAlert v-if="error" role="alert" color="error" variant="soft" :description="error" />

    <p v-else-if="rendering" role="status" class="text-sm text-muted">Rendering chart…</p>

    <div
      v-if="tooltip && !error"
      role="tooltip"
      class="pointer-events-none absolute z-10 w-max max-w-60 rounded-md border border-default bg-elevated px-3 py-2 text-xs whitespace-pre-wrap wrap-anywhere text-default shadow-sm"
      :class="{ '-translate-x-full': tooltip.alignEnd }"
      :style="{ left: `${tooltip.x}px`, top: `${tooltip.y}px` }"
    >
      {{ tooltip.text }}
    </div>
  </div>
</template>
