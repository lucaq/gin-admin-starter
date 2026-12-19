import { Select } from "antd";
import { setLanguage, useLanguage, type Language } from "@/i18n";

export function LanguageSwitch() {
  const language = useLanguage();
  return (
    <div data-testid="locale-switch">
      <Select<Language>
        aria-label="Language"
        value={language}
        onChange={(next) => setLanguage(next)}
        options={[
          { value: "en", label: "English" },
          { value: "zh-CN", label: "简体中文" },
        ]}
        style={{ minWidth: 105 }}
      />
    </div>
  );
}
