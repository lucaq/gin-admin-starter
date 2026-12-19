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
