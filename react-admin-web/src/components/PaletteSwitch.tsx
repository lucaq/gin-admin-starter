import { Select } from "antd";
import { t, useLanguage } from "@/i18n";
import {
  paletteColors,
  setPalette,
  usePalette,
  type PaletteName,
} from "@/styles/palette";

export function PaletteSwitch() {
  useLanguage();
  const palette = usePalette();
  const options: Array<{ value: PaletteName; label: string }> = [
    { value: "blue", label: t("蓝色") },
    { value: "green", label: t("绿色") },
  ];
  return (
    <div data-testid="palette-switch">
      <Select<PaletteName>
        aria-label={t("主题颜色")}
        title={t("主题颜色")}
        value={palette}
        onChange={(next) => setPalette(next)}
        options={options}
        optionRender={({ value, label }) => (
          <span className="palette-option">
            <span
              className="palette-swatch"
              style={{
                background: paletteColors(value as PaletteName).primary,
              }}
              aria-hidden="true"
            />
            {label}
          </span>
        )}
        style={{ minWidth: 88 }}
      />
    </div>
  );
}
