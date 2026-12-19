export const SUPER_PERMISSION = '*:*:*'

export function hasPermission(
  required: string | string[],
  granted: string[],
  match: 'some' | 'every' = 'some',
) {
  if (granted.includes(SUPER_PERMISSION)) return true

  const requiredList = Array.isArray(required) ? required : [required]
  if (requiredList.length === 0) return true

  return match === 'every'
    ? requiredList.every((permission) => granted.includes(permission))
    : requiredList.some((permission) => granted.includes(permission))
}
