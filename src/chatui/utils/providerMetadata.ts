// Ported from AstrBot dashboard (MIT, CodedThemes); see src/chatui/LICENSE.
export interface ProviderModelMetadata {
  modalities?: { input?: string[] }
  tool_call?: boolean
  reasoning?: boolean
  limit?: { context?: number }
}

export interface ProviderMetadataSource {
  model?: string
  modalities?: string[]
  max_context_tokens?: number
}

export interface ProviderCapabilityBadge {
  key: string
  icon: string
  enabled: boolean
  tooltip: string
}

export function contextLimit(
  provider: ProviderMetadataSource | null | undefined,
  metadata?: ProviderModelMetadata | null
): number {
  const context = Number(provider?.max_context_tokens) || Number(metadata?.limit?.context) || 0
  return Number.isFinite(context) && context > 0 ? context : 0
}

export function formatTokenCount(value: number): string {
  if (!Number.isFinite(value)) return ''
  const absValue = Math.abs(value)
  if (absValue >= 1_000_000) return `${formatCompactNumber(value / 1_000_000)}M`
  if (absValue >= 1_000) return `${formatCompactNumber(value / 1_000)}K`
  return `${Math.round(value)}`
}

export function formatContextLimit(
  provider: ProviderMetadataSource | null | undefined,
  metadata?: ProviderModelMetadata | null
): string {
  const context = contextLimit(provider, metadata)
  return context ? formatTokenCount(context) : ''
}

export function providerCapabilityBadges(
  provider: ProviderMetadataSource | null | undefined,
  metadata: ProviderModelMetadata | null | undefined,
  tm: (key: string, params?: Record<string, string>) => string
): ProviderCapabilityBadge[] {
  const inputs = metadata?.modalities?.input || []
  const providerModalities = provider?.modalities
  const modalities = Array.isArray(providerModalities) ? providerModalities : []
  const definitions = [
    {
      key: 'image',
      icon: 'mdi-image-outline',
      supported: inputs.includes('image'),
      enabled: modalities.includes('image'),
      label: tm('models.metadata.image')
    },
    {
      key: 'audio',
      icon: 'mdi-music-note-outline',
      supported: inputs.includes('audio'),
      enabled: modalities.includes('audio'),
      label: tm('models.metadata.audio')
    },
    {
      key: 'tool_use',
      icon: 'mdi-wrench-outline',
      supported: Boolean(metadata?.tool_call),
      enabled: modalities.includes('tool_use'),
      label: tm('models.metadata.toolUse')
    },
    {
      key: 'reasoning',
      icon: 'mdi-brain',
      supported: Boolean(metadata?.reasoning),
      enabled: Boolean(metadata?.reasoning),
      label: tm('models.metadata.reasoning')
    }
  ]

  return definitions
    .filter((item) => item.supported || item.enabled)
    .map((item) => ({
      key: item.key,
      icon: item.icon,
      enabled: !metadata || item.enabled,
      tooltip:
        metadata && !item.enabled
          ? tm('models.metadata.supportedDisabled', { capability: item.label })
          : tm('models.metadata.enabled', { capability: item.label })
    }))
}

function formatCompactNumber(value: number): string {
  const absValue = Math.abs(value)
  const rounded = absValue >= 10 ? Math.round(value) : Math.round(value * 10) / 10
  return String(rounded).replace(/\.0$/, '')
}

// In-source tests, stripped from the production bundle by the
// `import.meta.vitest` define in vite.config.ts.
if (import.meta.vitest) {
  const { describe, expect, it } = import.meta.vitest

  describe('contextLimit', () => {
    it('returns provider max_context_tokens when present', () => {
      expect(contextLimit({ max_context_tokens: 128_000 })).toBe(128_000)
    })

    it('falls back to metadata limit when provider value is absent', () => {
      expect(contextLimit(null, { limit: { context: 32_000 } })).toBe(32_000)
    })

    it('provider wins when both are present', () => {
      expect(
        contextLimit({ max_context_tokens: 50_000 }, { limit: { context: 32_000 } })
      ).toBe(50_000)
    })

    it('returns 0 when no limit is available', () => {
      expect(contextLimit(null)).toBe(0)
      expect(contextLimit(undefined)).toBe(0)
      expect(contextLimit({})).toBe(0)
    })

    it('returns 0 for non-positive provider values and falls through to metadata', () => {
      // Number(0) is falsy so the || chain continues to metadata
      expect(contextLimit({ max_context_tokens: 0 }, { limit: { context: 32_000 } })).toBe(32_000)
    })
  })

  describe('formatTokenCount', () => {
    it('formats millions', () => {
      expect(formatTokenCount(1_000_000)).toBe('1M')
      expect(formatTokenCount(1_500_000)).toBe('1.5M')
      expect(formatTokenCount(10_000_000)).toBe('10M')
    })

    it('formats thousands', () => {
      expect(formatTokenCount(1_000)).toBe('1K')
      expect(formatTokenCount(1_500)).toBe('1.5K')
      expect(formatTokenCount(128_000)).toBe('128K')
      expect(formatTokenCount(999_999)).toBe('1000K')
    })

    it('formats small values as plain integers', () => {
      expect(formatTokenCount(42)).toBe('42')
      expect(formatTokenCount(0)).toBe('0')
    })

    it('returns empty string for non-finite values', () => {
      expect(formatTokenCount(Number.NaN)).toBe('')
      expect(formatTokenCount(Number.POSITIVE_INFINITY)).toBe('')
    })
  })

  describe('formatContextLimit', () => {
    it('returns empty string when no context limit', () => {
      expect(formatContextLimit(null)).toBe('')
      expect(formatContextLimit(null, null)).toBe('')
      expect(formatContextLimit({})).toBe('')
    })

    it('formats the context limit from provider', () => {
      expect(formatContextLimit({ max_context_tokens: 128_000 })).toBe('128K')
    })

    it('formats the context limit from metadata', () => {
      expect(formatContextLimit(null, { limit: { context: 32_000 } })).toBe('32K')
    })
  })

  describe('providerCapabilityBadges', () => {
    const tm = (key: string, params?: Record<string, string>) =>
      params ? `${key}:${params.capability}` : key

    it('returns no badges when metadata and provider have no capabilities', () => {
      expect(providerCapabilityBadges(null, null, tm)).toEqual([])
    })

    it('includes image badge when metadata supports it', () => {
      const badges = providerCapabilityBadges(
        null,
        { modalities: { input: ['image'] } },
        tm
      )
      expect(badges.some((b) => b.key === 'image')).toBe(true)
    })

    it('marks a badge enabled when provider enables the modality', () => {
      const badges = providerCapabilityBadges(
        { modalities: ['image'] },
        { modalities: { input: ['image'] } },
        tm
      )
      const image = badges.find((b) => b.key === 'image')
      expect(image?.enabled).toBe(true)
    })

    it('marks a supported badge disabled when provider does not enable it', () => {
      const badges = providerCapabilityBadges(
        { modalities: [] },
        { modalities: { input: ['image'] } },
        tm
      )
      const image = badges.find((b) => b.key === 'image')
      expect(image?.enabled).toBe(false)
    })

    it('includes reasoning badge when metadata flags it', () => {
      const badges = providerCapabilityBadges(null, { reasoning: true }, tm)
      expect(badges.some((b) => b.key === 'reasoning')).toBe(true)
    })
  })
}
