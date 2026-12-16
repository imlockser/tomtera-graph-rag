<script setup lang="ts">
import shiki from '@comark/plugin-shiki'
import { Markdown, type MarkdownProps } from '@comark/vue'
import security from '@comark/vue/plugins/security'
import go from '@shikijs/langs/go'
import python from '@shikijs/langs/python'
import sql from '@shikijs/langs/sql'
import {
  ProseA,
  ProseBlockquote,
  ProseCode,
  ProseEm,
  ProseH1,
  ProseH2,
  ProseH3,
  ProseH4,
  ProseHr,
  ProseLi,
  ProseOl,
  ProseP,
  ProsePre,
  ProseStrong,
  ProseTable,
  ProseTbody,
  ProseTd,
  ProseTh,
  ProseThead,
  ProseTr,
  ProseUl,
} from '@nuxt/ui/components/prose'
import type { ProsePreProps } from '@nuxt/ui/components/prose/Pre.vue'
import { defineAsyncComponent } from 'vue'
import { chartBlocks, chartImagesPlugin, chartTag } from '@/chat/chart-markdown'

const props = defineProps<{
  text: string
  streaming?: boolean
  inlineCharts?: boolean
  codeBlock?: Pick<ProsePreProps, 'filename' | 'copy' | 'ui'>
}>()
const InlineArtifactChart = defineAsyncComponent(() => import('./InlineArtifactChart.vue'))

const configureCodeBlock: MarkdownProps['transformNode'] = ({ tag, props: attrs }) => {
  if (tag === 'pre' && props.codeBlock) {
    return { props: { ...attrs, ...props.codeBlock, code: props.text } }
  }
}

const components = {
  a: ProseA,
  blockquote: ProseBlockquote,
  code: ProseCode,
  em: ProseEm,
  h1: ProseH1,
  h2: ProseH2,
  h3: ProseH3,
  h4: ProseH4,
  hr: ProseHr,
  li: ProseLi,
  ol: ProseOl,
  p: ProseP,
  pre: ProsePre,
  strong: ProseStrong,
  table: ProseTable,
  tbody: ProseTbody,
  td: ProseTd,
  th: ProseTh,
  thead: ProseThead,
  tr: ProseTr,
  ul: ProseUl,
}
const plugins = [
  shiki({ languages: [go, python, sql] }),
  security({
    allowedTags: [...Object.keys(components), 'h5', 'h6', 'strong', 'em', 'del', 'br', 'span'],
    allowedProtocols: ['http', 'https', 'mailto'],
  }),
]
const options = { registerDefaultPlugins: false }
const chartPlugins = [chartImagesPlugin, ...plugins]
const chartComponents = { ...components, [chartTag]: InlineArtifactChart }
const chartEffects = [chartBlocks]
</script>

<template>
  <div
    class="chat-markdown min-w-0 [&_h5]:font-semibold [&_h6]:font-semibold"
    :class="
      !codeBlock
        ? [
            '[&_.comark-content]:flow-root',
            '[&_:is(h1,h2)]:mt-6 [&_:is(h1,h2)]:mb-3',
            '[&_h3]:mt-4 [&_h3]:mb-2',
            '[&_:is(h4,h5,h6)]:mt-3 [&_:is(h4,h5,h6)]:mb-2',
            '[&_p]:my-3 [&_p]:leading-relaxed',
            '[&_:is(ul,ol)]:my-3 [&_li]:my-1 [&_li]:leading-relaxed',
            '[&_hr]:my-4',
            '[&_.comark-content>:first-child]:mt-0 [&_.comark-content>:last-child]:mb-0',
          ]
        : undefined
    "
  >
    <Suspense>
      <Markdown
        :key="inlineCharts ? 'charts' : 'markdown'"
        :value="codeBlock ? `\`\`\`json\n${text}\n\`\`\`` : text"
        :streaming="streaming"
        :options="options"
        :plugins="inlineCharts ? chartPlugins : plugins"
        :components="inlineCharts ? chartComponents : components"
        :effects="inlineCharts ? chartEffects : undefined"
        :transform-node="codeBlock ? configureCodeBlock : undefined"
      />
    </Suspense>
  </div>
</template>

<style scoped>
/* Shiki emits light token colors inline and exposes the dark equivalents as variables. */
:global(.dark .chat-markdown .shiki span[style]) {
  color: var(--shiki-dark, inherit) !important;
  font-style: var(--shiki-dark-font-style, inherit) !important;
  font-weight: var(--shiki-dark-font-weight, inherit) !important;
  text-decoration: var(--shiki-dark-text-decoration, inherit) !important;
}
</style>
