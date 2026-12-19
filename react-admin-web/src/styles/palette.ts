import { useSyncExternalStore } from "react";
import { storageKey } from "@/config/app";
import palettes from "./palettes.json";

export type PaletteName = keyof typeof palettes;
export const paletteStorageKey = storageKey("palette", 1);
export const defaultPalette: PaletteName = "blue";

export function normalizePalette(value: unknown): PaletteName {
  return value === "green" ? "green" : defaultPalette;
}

function browserStorage(): Storage | undefined {
  try {
    return typeof window === "undefined" ? undefined : window.localStorage;
  } catch {
    return undefined;
  }
}

export function readPalette(storage?: Pick<Storage, "getItem">): PaletteName {
  try {
    return normalizePalette(storage?.getItem(paletteStorageKey));
  } catch {
    return defaultPalette;
  }
}

export function paletteColors(name: PaletteName) {
  return palettes[name];
}

export function applyPalette(
  value: unknown,
  root: Pick<HTMLElement, "style" | "dataset">,
) {
  const name = normalizePalette(value);
  const colors = paletteColors(name);
  const properties = {
    "--brand": colors.primary,
    "--action": colors.action,
    "--action-hover": colors.actionHover,
    "--action-active": colors.actionActive,
    "--brand-soft": colors.soft,
    "--brand-deep": colors.deep,
    "--sidebar": colors.sidebar,
    "--sidebar-hover": colors.sidebarHover,
    "--sidebar-submenu": colors.sidebarSubmenu,
    "--sidebar-submenu-hover": colors.sidebarSubmenuHover,
    "--canvas": colors.canvas,
    "--ink": colors.ink,
    "--muted": colors.muted,
    "--line": colors.line,
    "--header": colors.header,
    "--gradient-start": colors.gradientStart,
    "--gradient-end": colors.gradientEnd,
  };
  for (const [key, color] of Object.entries(properties)) {
    root.style.setProperty(key, color);
  }
  root.dataset.palette = name;
  return name;
}

let currentPalette: PaletteName = readPalette(browserStorage());
const listeners = new Set<() => void>();

function syncDocument() {
  if (typeof document === "undefined") return;
  applyPalette(currentPalette, document.documentElement);
  const meta = document.querySelector<HTMLMetaElement>(
    'meta[name="theme-color"]',
  );
  if (meta) meta.content = paletteColors(currentPalette).sidebar;
}
syncDocument();

export function getPalette() {
  return currentPalette;
}

export function setPalette(value: unknown, storage = browserStorage()) {
  const next = normalizePalette(value);
  try {
    storage?.setItem(paletteStorageKey, next);
  } catch {
    // Keep this session usable when storage is blocked.
  }
  if (next === currentPalette) return;
  currentPalette = next;
  syncDocument();
  listeners.forEach((listener) => listener());
}

function subscribe(listener: () => void) {
  listeners.add(listener);
  return () => {
    listeners.delete(listener);
  };
}

export function usePalette(): PaletteName {
  return useSyncExternalStore(subscribe, getPalette, () => defaultPalette);
}
