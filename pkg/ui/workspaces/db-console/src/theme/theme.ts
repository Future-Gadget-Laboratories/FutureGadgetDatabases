// Copyright 2026 Future Gadget Laboratories.
//
// Licensed under the Apache License, Version 2.0. See licenses/APL.txt.

export const THEME_STORAGE_KEY = "fgdb-theme";

export type ThemePreference = "light" | "dark" | "system";
export type ResolvedTheme = "light" | "dark";
export type ThemeListener = (theme: ResolvedTheme) => void;

const DARK_MEDIA_QUERY = "(prefers-color-scheme: dark)";

const listeners = new Set<ThemeListener>();
let stopInit: (() => void) | null = null;
// The last preference this page set or loaded. It keeps a choice in effect
// when storage cannot save it, so toggles and system changes still honor it.
let activePreference: ThemePreference | null = null;

// Storage, matchMedia and document can be missing or throw (SSR, Jest,
// restricted storage). Theme code must never break the page because of them.
function safely<T>(read: () => T, fallback: T): T {
  try {
    return read();
  } catch (_error) {
    return fallback;
  }
}

function getStorage(): Storage | null {
  return safely(
    () => (typeof window !== "undefined" ? window.localStorage : null),
    null,
  );
}

function getDarkMedia(): MediaQueryList | null {
  return safely(
    () =>
      typeof window !== "undefined" && typeof window.matchMedia === "function"
        ? window.matchMedia(DARK_MEDIA_QUERY)
        : null,
    null,
  );
}

function isPreference(value: unknown): value is ThemePreference {
  return value === "light" || value === "dark" || value === "system";
}

/** The saved preference, or "system" when none is saved or it is invalid. */
export function getStoredPreference(): ThemePreference {
  const stored = safely<string | null>(
    () => getStorage()?.getItem(THEME_STORAGE_KEY) ?? null,
    null,
  );
  return isPreference(stored) ? stored : "system";
}

/**
 * The preference in effect: the last one set or loaded on this page, else the
 * saved one, else "system".
 */
export function getActivePreference(): ThemePreference {
  return activePreference ?? getStoredPreference();
}

/** The theme shown for a preference. "system" follows prefers-color-scheme. */
export function resolveTheme(preference: ThemePreference): ResolvedTheme {
  if (preference === "light" || preference === "dark") {
    return preference;
  }
  return safely<ResolvedTheme>(
    () => (getDarkMedia()?.matches ? "dark" : "light"),
    "light",
  );
}

/** Sets or removes data-theme="dark" on the root and notifies subscribers. */
export function applyTheme(preference: ThemePreference): ResolvedTheme {
  const theme = resolveTheme(preference);
  safely(() => {
    const root = document.documentElement;
    if (theme === "dark") {
      root.setAttribute("data-theme", "dark");
    } else {
      root.removeAttribute("data-theme");
    }
  }, undefined);
  listeners.forEach(listener => listener(theme));
  return theme;
}

/** Saves the preference, then applies it. A failed save still applies it. */
export function setThemePreference(preference: ThemePreference): ResolvedTheme {
  activePreference = preference;
  safely(() => getStorage()?.setItem(THEME_STORAGE_KEY, preference), undefined);
  return applyTheme(preference);
}

/** The theme currently in effect for the active preference. */
export function getCurrentTheme(): ResolvedTheme {
  return resolveTheme(getActivePreference());
}

/** Forgets the in-memory preference. For tests that reset theme state. */
export function resetThemeStateForTests(): void {
  activePreference = null;
}

/** Switches light and dark, saves the explicit choice, and returns the theme. */
export function toggleTheme(): ResolvedTheme {
  const next: ResolvedTheme = getCurrentTheme() === "dark" ? "light" : "dark";
  return setThemePreference(next);
}

/** Calls listener after each applied theme. Returns an unsubscribe function. */
export function subscribeToTheme(listener: ThemeListener): () => void {
  listeners.add(listener);
  return () => {
    listeners.delete(listener);
  };
}

/**
 * Applies the saved or system theme and keeps it in sync: it follows
 * prefers-color-scheme while the preference is "system", and follows saves
 * made in other tabs. Returns a function that removes both listeners.
 */
export function initTheme(): () => void {
  if (stopInit) {
    stopInit();
  }
  // Keep an in-memory choice that storage may not have saved.
  const preference = activePreference ?? getStoredPreference();
  activePreference = preference;
  applyTheme(preference);

  const media = getDarkMedia();
  const onSystemChange = () => {
    if (getActivePreference() === "system") {
      applyTheme("system");
    }
  };
  // Remove the listener with the same method that added it.
  let unregisterMedia: (() => void) | null = null;
  // Listener calls can throw in odd browsers, so they are guarded like storage.
  safely(() => {
    if (media && typeof media.addEventListener === "function") {
      media.addEventListener("change", onSystemChange);
      unregisterMedia = () =>
        media.removeEventListener("change", onSystemChange);
    } else if (media && typeof media.addListener === "function") {
      // Older Safari only supports the deprecated API.
      media.addListener(onSystemChange);
      unregisterMedia = () => media.removeListener(onSystemChange);
    }
  }, undefined);

  const onStorage = (event: StorageEvent) => {
    // sessionStorage.clear() can send key null, and other areas are unrelated.
    // Ignore events from any area other than localStorage, or when the area
    // cannot be read.
    const area = safely(() => event.storageArea, null);
    if (!area || area !== getStorage()) {
      return;
    }
    if (event.key === THEME_STORAGE_KEY || event.key === null) {
      const saved = getStoredPreference();
      activePreference = saved;
      applyTheme(saved);
    }
  };
  safely(() => window.addEventListener("storage", onStorage), undefined);

  const stop = () => {
    safely(() => unregisterMedia?.(), undefined);
    safely(() => window.removeEventListener("storage", onStorage), undefined);
    if (stopInit === stop) {
      stopInit = null;
    }
  };
  stopInit = stop;
  return stop;
}
