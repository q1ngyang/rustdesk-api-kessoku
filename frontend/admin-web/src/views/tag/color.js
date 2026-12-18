// Element Plus emits rgb for opaque colors even with show-alpha enabled.
// Flutter expects an unsigned 32-bit ARGB integer.
export function toFlutterColor (value) {
  const match = /^rgba?\(\s*(\d+),\s*(\d+),\s*(\d+)(?:,\s*(\d*\.?\d+))?\s*\)$/i.exec(value)
  if (!match) return null
  const [, red, green, blue, alpha = '1'] = match
  if (Number(alpha) > 1 || [red, green, blue].some(channel => Number(channel) > 255)) return null
  return Math.round(Number(alpha) * 255) * 0x1000000 + Number(red) * 0x10000 + Number(green) * 0x100 + Number(blue)
}
