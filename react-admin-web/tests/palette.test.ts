import { afterEach, describe, expect, it, vi } from "vitest";
import {
  applyPalette,
  getPalette,
  normalizePalette,
  paletteColors,
  paletteStorageKey,
  readPalette,
  setPalette,
} from "@/styles/palette";
import { storageKey } from "@/config/app";

function fakeStorage(): Storage {
  const data = new Map<string, string>();
  return {
    get length() {
      return data.size;
    },
    clear: () => data.clear(),
    getItem: (key) => data.get(key) ?? null,
    key: (index) => Array.from(data.keys())[index] ?? null,
    removeItem: (key) => {
      data.delete(key);
    },
    setItem: (key, value) => {
      data.set(key, value);
    },
  };
}

afterEach(() => {
  vi.unstubAllGlobals();
  setPalette("blue", fakeStorage());
});

describe("React color palette", () => {
  it("defaults to blue and recognizes only the supported palette names", () => {
    expect(normalizePalette(undefined)).toBe("blue");
    expect(normalizePalette("invalid")).toBe("blue");
    expect(normalizePalette("green")).toBe("green");
    expect(readPalette(fakeStorage())).toBe("blue");
    expect(paletteStorageKey).toBe(storageKey("palette", 1));
  });

  it("persists a scoped choice and safely falls back when storage fails", () => {
    const storage = fakeStorage();
    setPalette("green", storage);
    expect(getPalette()).toBe("green");
    expect(storage.getItem(paletteStorageKey)).toBe("green");
    expect(readPalette(storage)).toBe("green");
    storage.setItem(paletteStorageKey, "bad");
    expect(readPalette(storage)).toBe("blue");
    setPalette("blue", {
      ...storage,
      setItem: () => {
        throw new Error("unavailable");
      },
    } as Storage);
    expect(getPalette()).toBe("blue");
  });

  it("applies all shared CSS palette properties and switches without stale values", () => {
    const values = new Map<string, string>();
    const root = {
      dataset: {},
      style: {
        setProperty: (name: string, value: string) => values.set(name, value),
      },
    } as unknown as Pick<HTMLElement, "dataset" | "style">;
    const meta = { content: "" };
    vi.stubGlobal("document", {
      documentElement: root,
      querySelector: () => meta,
    });

    applyPalette("green", root);
    expect(root.dataset.palette).toBe("green");
    expect(values.get("--brand")).toBe("#079447");
    expect(values.get("--gradient-start")).toBe("#12b961");
    expect(values.get("--sidebar")).toBe("#0d2b20");

    setPalette("green", fakeStorage());
    setPalette("blue", fakeStorage());
    expect(root.dataset.palette).toBe("blue");
    expect(values.get("--brand")).toBe("#409eff");
    expect(values.get("--brand-soft")).toBe("#ecf5ff");
    expect(values.get("--sidebar")).toBe("#304156");
    expect(values.get("--sidebar-submenu-hover")).toBe("#001528");
    expect(values.get("--gradient-end")).toBe("#337ecc");
    expect(meta.content).toBe(paletteColors("blue").sidebar);
    expect(values.size).toBe(17);
    expect(values.get("--action")).toBe("#0969da");
  });
});
