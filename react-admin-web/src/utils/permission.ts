function matchesPermission(granted: string, required: string) {
  if (granted === "*" || granted === required) return true;
  if (!granted.endsWith(":*")) return false;
  return required.startsWith(granted.slice(0, -1));
}

export function hasPermission(granted: string[], required?: string | string[]) {
  if (!required || (Array.isArray(required) && required.length === 0))
    return true;
  const needed = Array.isArray(required) ? required : [required];
  return needed.every((code) =>
    granted.some((item) => matchesPermission(item, code)),
  );
}
