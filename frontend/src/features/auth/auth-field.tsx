const inputClass =
  "h-10 w-full rounded-lg border border-input bg-background px-3 text-sm focus-visible:outline-2 focus-visible:outline-ring"

export function AuthField({
  label,
  name,
  password,
  autocomplete,
  minLength,
  maxLength,
}: {
  label: string
  name: string
  password?: boolean
  autocomplete?: string
  minLength?: number
  maxLength: number
}) {
  return (
    <label className="grid gap-2 text-sm font-medium">
      {label}
      <input
        className={inputClass}
        name={name}
        type={password ? "password" : "text"}
        autoComplete={autocomplete}
        required
        minLength={minLength}
        maxLength={maxLength}
      />
    </label>
  )
}
