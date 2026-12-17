export function regionOptions(locale) {
  const regions = Intl.DisplayNames && new Intl.DisplayNames(locale, { type:'region', fallback:'none' })
  const result = []
  for (const a of 'ABCDEFGHIJKLMNOPQRSTUVWXYZ') {
    for (const b of 'ABCDEFGHIJKLMNOPQRSTUVWXYZ') {
      const code = a + b
      const name = regions?.of(code)
      if (name || !regions) result.push({ code, label: name ? name + ' · ' + code : code })
    }
  }
  return result.sort((a, b) => a.label.localeCompare(b.label, locale))
}
