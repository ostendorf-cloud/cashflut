// SPDX-License-Identifier: Elastic-2.0

import { categoryColors } from '../app/utils/categoryMarks'
import { readFileSync } from 'node:fs'
import { browserColor } from '@cashflut/theme/browser'
import { describe, expect, it } from 'vitest'

// The colors of the app, the documentation and the landing page are oklch values in one file. This
// reads them and checks the contrast of the pairs that the components use: 4.5:1 for text, 3:1 for
// the border of a control and the focus ring.
const css = readFileSync(new URL('../../../packages/theme/tokens.css', import.meta.url), 'utf8')

type Rgb = [number, number, number]

function tokens(selector: string): Record<string, Rgb> {
  const start = css.indexOf(`${selector} {`)
  const block = css.slice(start, css.indexOf('}', start))
  const result: Record<string, Rgb> = {}
  for (const match of block.matchAll(/--([\w-]+):\s*oklch\(([\d.]+) ([\d.]+) ([\d.]+)\);/g)) {
    result[match[1]!] = toSrgb(Number(match[2]), Number(match[3]), Number(match[4]))
  }
  return result
}

/** An oklch color as sRGB channels from 0 to 1, clipped to the gamut. */
function toSrgb(lightness: number, chroma: number, hue: number): Rgb {
  const a = chroma * Math.cos((hue * Math.PI) / 180)
  const b = chroma * Math.sin((hue * Math.PI) / 180)
  const l = (lightness + 0.3963377774 * a + 0.2158037573 * b) ** 3
  const m = (lightness - 0.1055613458 * a - 0.0638541728 * b) ** 3
  const s = (lightness - 0.0894841775 * a - 1.291485548 * b) ** 3
  const encode = (linear: number) => {
    const value = Math.min(1, Math.max(0, linear))
    return value <= 0.0031308 ? 12.92 * value : 1.055 * value ** (1 / 2.4) - 0.055
  }
  return [
    encode(4.0767416621 * l - 3.3077115913 * m + 0.2309699292 * s),
    encode(-1.2684380046 * l + 2.6097574011 * m - 0.3413193965 * s),
    encode(-0.0041960863 * l - 0.7034186147 * m + 1.707614701 * s),
  ]
}

function luminance(color: Rgb): number {
  const [r, g, b] = color.map((c) => (c <= 0.04045 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4))
  return 0.2126 * r! + 0.7152 * g! + 0.0722 * b!
}

function contrast(a: Rgb, b: Rgb): number {
  const [light, dark] = [luminance(a), luminance(b)].sort((x, y) => y - x)
  return (light! + 0.05) / (dark! + 0.05)
}

const surfaces = ['background', 'card', 'muted', 'accent']
const textPairs: [string, string][] = [
  ...['foreground', 'muted-foreground', 'primary', 'destructive', 'payment-in', 'payment-out'].flatMap(
    (text) => surfaces.map((surface): [string, string] => [text, surface]),
  ),
  ['card-foreground', 'card'],
  ['popover-foreground', 'popover'],
  ['primary-foreground', 'primary'],
  ['secondary-foreground', 'secondary'],
  ['accent-foreground', 'accent'],
  ['sidebar-foreground', 'sidebar'],
  ['sidebar-primary-foreground', 'sidebar-primary'],
  ['sidebar-accent-foreground', 'sidebar-accent'],
]

const controlPairs: [string, string][] = [
  ['input', 'background'],
  ['input', 'card'],
  ['ring', 'background'],
  ['ring', 'card'],
  ['sidebar-ring', 'sidebar'],
  ['sidebar-ring', 'sidebar-accent'],
  ...surfaces.map((surface): [string, string] => ['chart-1', surface]),
]

it('matches the sRGB values of the surfaces and browser colors', () => {
  const hex = (color: Rgb) =>
    `#${color
      .map((c) =>
        Math.round(c * 255)
          .toString(16)
          .padStart(2, '0'),
      )
      .join('')}`
  expect(hex(tokens(':root').muted!)).toBe('#f1f9f3')
  expect(hex(tokens(':root').accent!)).toBe('#e3f4e8')
  expect(hex(tokens(':root').primary!)).toBe(browserColor('light'))
  expect(hex(tokens('.dark').primary!)).toBe(browserColor('dark'))
})

describe.each([
  ['light', ':root'],
  ['dark', '.dark'],
])('the %s theme', (_name, selector) => {
  const theme = tokens(selector)
  it.each(categoryColors)('keeps the %s category mark legible', (color) => {
    expect(
      contrast(theme['category-' + color]!, theme['category-' + color + '-background']!),
    ).toBeGreaterThanOrEqual(4.5)
  })

  it.each(categoryColors)('keeps the %s category fill distinct from its surfaces', (color) => {
    for (const surface of surfaces) {
      expect(contrast(theme[`category-${color}-fill`]!, theme[surface]!), surface).toBeGreaterThanOrEqual(3)
    }
  })

  it('defines every token it checks', () => {
    for (const name of [...textPairs, ...controlPairs].flat()) expect(theme[name], name).toBeDefined()
  })
  it('keeps the field behind a logo light', () => {
    expect(luminance(theme.logo!)).toBeGreaterThan(0.9)
  })
  it.each(surfaces)('keeps primary button text legible on hover over %s', (surface) => {
    // Shared buttons use hover:bg-primary/90, composited over the surrounding surface.
    const hover = theme.primary!.map((channel, i) => 0.9 * channel + 0.1 * theme[surface]![i]!) as Rgb
    expect(contrast(theme['primary-foreground']!, hover)).toBeGreaterThanOrEqual(4.5)
  })
  it('keeps forecast bounds distinct from the shaded range', () => {
    const stroke = theme['chart-1']!
    const fill = stroke.map((channel, i) => 0.2 * channel + 0.8 * theme.background![i]!) as Rgb
    expect(contrast(stroke, fill)).toBeGreaterThanOrEqual(3)
  })
  it.each(textPairs)('%s on %s has 4.5:1 for text', (foreground, background) => {
    expect(contrast(theme[foreground]!, theme[background]!)).toBeGreaterThanOrEqual(4.5)
  })
  it.each(controlPairs)('%s on %s has 3:1 for a control', (control, background) => {
    expect(contrast(theme[control]!, theme[background]!)).toBeGreaterThanOrEqual(3)
  })
})
