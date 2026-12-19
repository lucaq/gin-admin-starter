import { t, useLanguage } from "@/i18n";
interface StatusPillProps {
  active: boolean;
  activeText?: string;
  inactiveText?: string;
}

export function StatusPill({
  active,
  activeText = t("正常"),
  inactiveText = t("停用"),
}: StatusPillProps) {
  useLanguage();
  return (
    <span
      className={`status-pill ${active ? "status-pill--active" : "status-pill--inactive"}`}
    >
      <i />
      {active ? activeText : inactiveText}
    </span>
  );
}
