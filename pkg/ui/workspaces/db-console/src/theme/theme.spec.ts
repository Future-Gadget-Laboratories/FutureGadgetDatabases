// Copyright 2026 Future Gadget Laboratories.
//
// Licensed under the Apache License, Version 2.0. See licenses/APL.txt.

import {
  applyTheme,
  getActivePreference,
  getStoredPreference,
  initTheme,
  resetThemeStateForTests,
  resolveTheme,
  setThemePreference,
  THEME_STORAGE_KEY,
  toggleTheme,
} from "./theme";

type MediaListener = () => void;

interface FakeDarkMedia {
  setDark: (dark: boolean) => void;
  listenerCount: () => number;
  restore: () => void;
}

// Replaces window.matchMedia with a dark-scheme query that tests control.
function mockDarkMedia(initial: boolean): FakeDarkMedia {
  const original = window.matchMedia;
  let matches = initial;
  const listeners = new Set<MediaListener>();
  const media = {
    get matches() {
      return matches;
    },
    media: "(prefers-color-scheme: dark)",
    addEventListener: (_type: string, listener: MediaListener) => {
      listeners.add(listener);
    },
    removeEventListener: (_type: string, listener: MediaListener) => {
      listeners.delete(listener);
    },
  };
  window.matchMedia = jest.fn(
    () => media,
  ) as unknown as typeof window.matchMedia;
  return {
    setDark: (dark: boolean) => {
      matches = dark;
      listeners.forEach(listener => listener());
    },
    listenerCount: () => listeners.size,
    restore: () => {
      window.matchMedia = original;
    },
  };
}

const themeAttribute = () =>
  document.documentElement.getAttribute("data-theme");

// Makes every localStorage read and write throw, as restricted storage does.
function breakStorage() {
  jest.spyOn(Storage.prototype, "getItem").mockImplementation(() => {
    throw new Error("storage denied");
  });
  jest.spyOn(Storage.prototype, "setItem").mockImplementation(() => {
    throw new Error("storage denied");
  });
}

describe("theme", () => {
  let media: FakeDarkMedia;
  let stop: (() => void) | null;

  beforeEach(() => {
    window.localStorage.clear();
    resetThemeStateForTests();
    document.documentElement.removeAttribute("data-theme");
    media = mockDarkMedia(false);
    stop = null;
  });

  afterEach(() => {
    if (stop) {
      stop();
    }
    media.restore();
    jest.restoreAllMocks();
  });

  it("defaults to the system preference when nothing is saved", () => {
    expect(getStoredPreference()).toBe("system");
  });

  it("uses a saved preference over the system setting", () => {
    media.setDark(true);
    window.localStorage.setItem(THEME_STORAGE_KEY, "light");
    stop = initTheme();
    expect(themeAttribute()).toBeNull();
  });

  it("ignores an invalid saved value", () => {
    window.localStorage.setItem(THEME_STORAGE_KEY, "sepia");
    expect(getStoredPreference()).toBe("system");
    stop = initTheme();
    expect(themeAttribute()).toBeNull();
  });

  it("persists the chosen preference under the storage key", () => {
    setThemePreference("dark");
    expect(window.localStorage.getItem(THEME_STORAGE_KEY)).toBe("dark");
    expect(getStoredPreference()).toBe("dark");
    expect(themeAttribute()).toBe("dark");
  });

  it("sets and removes data-theme when applying a theme", () => {
    applyTheme("dark");
    expect(themeAttribute()).toBe("dark");
    applyTheme("light");
    expect(themeAttribute()).toBeNull();
    media.setDark(true);
    applyTheme("system");
    expect(themeAttribute()).toBe("dark");
  });

  it("follows system changes only while the preference is system", () => {
    stop = initTheme();
    expect(media.listenerCount()).toBe(1);

    media.setDark(true);
    expect(themeAttribute()).toBe("dark");

    setThemePreference("light");
    media.setDark(false);
    media.setDark(true);
    expect(themeAttribute()).toBeNull();
  });

  it("stops listening when the returned function is called", () => {
    stop = initTheme();
    stop();
    stop = null;
    expect(media.listenerCount()).toBe(0);
  });

  it("applies a save made in another tab", () => {
    stop = initTheme();
    window.localStorage.setItem(THEME_STORAGE_KEY, "dark");
    window.dispatchEvent(
      new StorageEvent("storage", {
        key: THEME_STORAGE_KEY,
        newValue: "dark",
        storageArea: window.localStorage,
      }),
    );
    expect(themeAttribute()).toBe("dark");
  });

  it("ignores a null-key event from sessionStorage after a failed save", () => {
    breakStorage();
    stop = initTheme();
    expect(setThemePreference("dark")).toBe("dark");
    window.dispatchEvent(
      new StorageEvent("storage", {
        key: null,
        storageArea: window.sessionStorage,
      }),
    );
    expect(themeAttribute()).toBe("dark");
  });

  it("applies the saved value on a localStorage theme-key event", () => {
    stop = initTheme();
    setThemePreference("dark");
    window.localStorage.setItem(THEME_STORAGE_KEY, "light");
    window.dispatchEvent(
      new StorageEvent("storage", {
        key: THEME_STORAGE_KEY,
        storageArea: window.localStorage,
      }),
    );
    expect(themeAttribute()).toBeNull();
  });

  it("keeps an unsaved choice when initTheme runs again", () => {
    breakStorage();
    setThemePreference("dark");
    stop = initTheme();
    expect(themeAttribute()).toBe("dark");
    expect(getActivePreference()).toBe("dark");
  });

  it("removes the media listener with the method that added it", () => {
    const calls: string[] = [];
    const legacyListeners = new Set<MediaListener>();
    const legacy = {
      matches: false,
      addListener: (listener: MediaListener) => {
        calls.push("add");
        legacyListeners.add(listener);
      },
      removeListener: (listener: MediaListener) => {
        calls.push("remove");
        legacyListeners.delete(listener);
      },
    };
    window.matchMedia = jest.fn(
      () => legacy,
    ) as unknown as typeof window.matchMedia;
    stop = initTheme();
    expect(calls).toEqual(["add"]);
    stop();
    stop = null;
    expect(calls).toEqual(["add", "remove"]);
    expect(legacyListeners.size).toBe(0);
  });

  it("toggles between light and dark and saves the explicit choice", () => {
    expect(toggleTheme()).toBe("dark");
    expect(window.localStorage.getItem(THEME_STORAGE_KEY)).toBe("dark");
    expect(themeAttribute()).toBe("dark");

    expect(toggleTheme()).toBe("light");
    expect(window.localStorage.getItem(THEME_STORAGE_KEY)).toBe("light");
    expect(themeAttribute()).toBeNull();
  });

  it("does not throw when storage throws", () => {
    jest.spyOn(Storage.prototype, "getItem").mockImplementation(() => {
      throw new Error("storage denied");
    });
    jest.spyOn(Storage.prototype, "setItem").mockImplementation(() => {
      throw new Error("storage denied");
    });
    expect(getStoredPreference()).toBe("system");
    expect(() => setThemePreference("dark")).not.toThrow();
    expect(themeAttribute()).toBe("dark");
    expect(() => {
      stop = initTheme();
    }).not.toThrow();
  });

  it("does not throw when matchMedia throws or is missing", () => {
    window.matchMedia = () => {
      throw new Error("matchMedia unavailable");
    };
    expect(resolveTheme("system")).toBe("light");
    expect(() => {
      stop = initTheme();
    }).not.toThrow();

    window.matchMedia = undefined as unknown as typeof window.matchMedia;
    expect(resolveTheme("system")).toBe("light");
    expect(() => applyTheme("system")).not.toThrow();
  });

  it("keeps alternating on repeated toggles when storage throws", () => {
    breakStorage();
    expect(toggleTheme()).toBe("dark");
    expect(themeAttribute()).toBe("dark");
    expect(toggleTheme()).toBe("light");
    expect(themeAttribute()).toBeNull();
    expect(toggleTheme()).toBe("dark");
    expect(themeAttribute()).toBe("dark");
  });

  it("keeps an explicit choice when a system change arrives", () => {
    breakStorage();
    stop = initTheme();
    expect(toggleTheme()).toBe("dark");
    media.setDark(true);
    media.setDark(false);
    expect(themeAttribute()).toBe("dark");
    expect(toggleTheme()).toBe("light");
    expect(themeAttribute()).toBeNull();
  });

  it("does not throw when media listeners throw or cannot be read", () => {
    const fail = () => {
      throw new Error("listener denied");
    };
    window.matchMedia = jest.fn(() => ({
      matches: false,
      addEventListener: fail,
      removeEventListener: fail,
      addListener: fail,
      removeListener: fail,
    })) as unknown as typeof window.matchMedia;
    expect(() => {
      stop = initTheme();
    }).not.toThrow();
    expect(() => stop?.()).not.toThrow();

    const unreadable = { matches: false };
    Object.defineProperty(unreadable, "addEventListener", { get: fail });
    Object.defineProperty(unreadable, "removeEventListener", { get: fail });
    window.matchMedia = jest.fn(
      () => unreadable,
    ) as unknown as typeof window.matchMedia;
    expect(() => {
      stop = initTheme();
    }).not.toThrow();
    expect(() => stop?.()).not.toThrow();
  });
});
