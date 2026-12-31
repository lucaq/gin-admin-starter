import { t, getLanguage } from "@/i18n";
export function formatDateTime(value?: string) {
  if (!value) return "—";
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return value;
  return new Intl.DateTimeFormat(
    getLanguage() === "zh-CN" ? "zh-CN" : "en-US",
    {
      year: "numeric",
      month: "2-digit",
      day: "2-digit",
      hour: "2-digit",
      minute: "2-digit",
    },
  ).format(date);
}

export function getInitials(value?: string) {
  const text = value?.trim();
  if (!text) return t("管");
  return text.slice(0, 2).toUpperCase();
}

export async function passwordValidator(_: unknown, value?: string) {
  if (!value) return;
  const min = Number(import.meta.env.VITE_AUTH_PASSWORD_MIN_LENGTH ?? 10);
  if (new TextEncoder().encode(value).length > 72)
    throw new Error(t("新密码不能超过 72 个 UTF-8 字节"));
  if (Array.from(value).length < min)
    throw new Error(t("新密码至少需要 {0} 位", min));
  if (!/[a-zA-Z]/.test(value) || !/[0-9]/.test(value))
    throw new Error(t("新密码必须同时包含字母和数字"));
}

// Stored initials are text. Only same-origin paths are image sources.
export function avatarSource(raw?: string) {
  if (
    !raw ||
    !raw.startsWith("/") ||
    raw.startsWith("//") ||
    raw.includes("\\")
  )
    return undefined;
  try {
    const url = new URL(raw, window.location.origin);
    return url.origin === window.location.origin ? url.href : undefined;
  } catch {
    return undefined;
  }
}
