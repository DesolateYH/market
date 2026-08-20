import { useState } from 'react'
import { Input } from '@/components/ui/input'

/** Parses a field that may legitimately be blank. */
function numberOrUndefined(raw: string): number | undefined {
  const trimmed = raw.trim()
  if (trimmed === '') return undefined
  const parsed = Number(trimmed)
  return Number.isFinite(parsed) ? parsed : undefined
}

/**
 * A number input that keeps 「没说」 apart from 0.
 *
 * The text is held locally rather than rendered back from the number, because
 * parsing every keystroke and re-rendering the result eats a half-typed "105." and
 * makes the field impossible to type a decimal into.
 */
export function NumField({
  label,
  value,
  placeholder,
  onChange,
}: {
  label: string
  value: number | undefined
  placeholder?: string
  onChange: (next: number | undefined) => void
}) {
  const [text, setText] = useState(value === undefined ? '' : String(value))
  return (
    <label className="block text-xs text-muted-foreground">
      {label}
      <Input
        aria-label={label}
        className="mt-1"
        inputMode="decimal"
        placeholder={placeholder}
        value={text}
        onChange={(event) => {
          setText(event.target.value)
          onChange(numberOrUndefined(event.target.value))
        }}
      />
    </label>
  )
}
