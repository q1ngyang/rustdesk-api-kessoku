// The request validator counts Unicode code points, while storage has a byte limit.
export function passwordLengthError(value) {
  const length = [...(value || '')].length
  if (length < 12 || length > 128) return 'PasswordLengthInvalid'
  return new TextEncoder().encode(value).length > 128 ? 'PasswordByteLimit' : ''
}
