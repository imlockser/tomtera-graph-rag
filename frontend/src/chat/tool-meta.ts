interface ToolMeta {
  label: string
  icon: string
}

const tools = new Map<string, ToolMeta>([
  [
    'mcp-get_hourly_solar_generation',
    {
      label: 'Get solar generation',
      icon: 'i-lucide-sun',
    },
  ],
  [
    'query_table',
    {
      label: 'Query table',
      icon: 'i-lucide-table',
    },
  ],
  [
    'plot_table',
    {
      label: 'Plot chart',
      icon: 'i-lucide-chart-no-axes-column',
    },
  ],
])

export function getToolMeta(name: string): ToolMeta {
  return (
    tools.get(name) ?? {
      label: name
        .replace(/^mcp[-_]/, '')
        .replace(/[_-]+/g, ' ')
        .replace(/^./, (char) => char.toUpperCase()),
      icon: 'i-lucide-wrench',
    }
  )
}
