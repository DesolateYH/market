/** Format a timestamp as a locale datetime; returns "—" for missing or
 * unparseable input so views never render the literal "Invalid Date". */
export function formatDateTime(value?: string | number | null): string {
  if (value == null || value === '') return '—'
  const d = new Date(value)
  return Number.isNaN(d.getTime()) ? '—' : d.toLocaleString()
}
