import type { ComarkPlugin, ElementNode, MarkdownProps, Node } from '@comark/vue'
import { isArtifactRef } from './events'

export const chartTag = 'inline-artifact-chart'
const chartImages = new WeakMap<ElementNode, { artifactRef: string; title: string }>()
const phrasingTags = new Set([
  'p', 'h1', 'h2', 'h3', 'h4', 'h5', 'h6', 'a', 'em', 'strong', 'del', 'span',
])

export const chartImagesPlugin: ComarkPlugin = {
  name: 'chart-images',
  post({ tree, reusableNodes }) {
    function mark(node: Node) {
      if (typeof node === 'string' || node[0] === null || node[0] === 'pre' || node[0] === 'code') return
      if (node[0] === 'img' && !node[1].$?.html) {
        const { src, alt, $ } = node[1]
        const ref = typeof src === 'string' && src.startsWith('chart:') ? src.slice(6) : undefined
        if (isArtifactRef(ref)) {
          chartImages.set(node, {
            artifactRef: ref,
            title: typeof alt === 'string' ? alt : '',
          })
          // Keep the marker out of URL handling and retain Comark's streaming positions.
          node[0] = 'span'
          node[1] = $ ? { $ } : {}
        }
      }
      const [, , ...children] = node
      for (const child of children) mark(child)
    }

    for (const node of tree.nodes.slice(reusableNodes?.length ?? 0)) mark(node)
  },
}

export const chartBlocks: NonNullable<MarkdownProps['effects']>[number] = {
  name: 'chart-blocks',
  apply(nodes) {
    const occurrences = new Map<string, number>()

    function expand(node: Node): Node[] {
      if (typeof node === 'string' || node[0] === null) return [node]
      const marker = chartImages.get(node)
      if (marker) {
        const count = (occurrences.get(marker.artifactRef) ?? 0) + 1
        occurrences.set(marker.artifactRef, count)
        return [[chartTag, { ...marker, $: { key: `chart:${marker.artifactRef}:${count}` } }]]
      }

      const [tag, attrs, ...original] = node
      const children = original.flatMap(expand)
      if (
        children.length === original.length &&
        children.every((child, i) => child === original[i])
      ) {
        return [node]
      }
      if (!phrasingTags.has(tag)) return [[tag, attrs, ...children]]

      const blocks: Node[] = []
      let text: Node[] = []
      let emittedText = false
      function flush() {
        if (text.some((child) => typeof child !== 'string' || child.trim())) {
          const props = { ...attrs }
          if (emittedText) delete props.id
          blocks.push([tag, props, ...text])
          emittedText = true
        }
        text = []
      }
      for (const child of children) {
        if (Array.isArray(child) && child[0] === chartTag) {
          flush()
          blocks.push(child)
        } else {
          text.push(child)
        }
      }
      flush()
      return blocks
    }

    return nodes.flatMap(expand)
  },
}
