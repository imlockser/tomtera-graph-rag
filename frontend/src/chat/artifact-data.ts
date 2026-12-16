import type { Artifact } from './api'
import { record } from './events'

export function resolveArtifactData(artifact: Artifact): Record<string, unknown> {
  const { data, path } = artifact
  if (path === null || path === '') return data
  if (!path.startsWith('/') || /~(?![01])/.test(path)) {
    throw new Error('Artifact path must be a valid JSON Pointer.')
  }

  let value: unknown = data
  for (const token of path.slice(1).split('/')) {
    const key = token.replace(/~1/g, '/').replace(/~0/g, '~')
    const object = record(value)
    if (object && Object.hasOwn(object, key)) {
      value = object[key]
    } else if (
      Array.isArray(value) &&
      /^(?:0|[1-9][0-9]*)$/.test(key) &&
      Number(key) < value.length
    ) {
      value = value[Number(key)]
    } else {
      throw new Error('Artifact path was not found in the data.')
    }
  }

  const object = record(value)
  if (!object) throw new Error('Artifact path must select a JSON object.')
  return object
}
