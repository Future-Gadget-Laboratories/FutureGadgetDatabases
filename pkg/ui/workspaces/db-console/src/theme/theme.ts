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
  safely(() => getStorage()?.setItem(THEME_STORAGE_KEY, preference), undefined);
  return applyTheme(preference);
}

/** The theme currently in effect for the saved preference. */
export function getCurrentTheme(): ResolvedTheme {
  return resolveTheme(getStoredPreference());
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
  applyTheme(getStoredPreference());

  const media = getDarkMedia();
  const onSystemChange = () => {
    if (getStoredPreference() === "system") {
      applyTheme("system");
    }
  };
  if (media) {
    if (typeof media.addEventListener === "function") {
      media.addEventListener("change", onSystemChange);
    } else if (typeof media.addListener === "function") {
      // Older Safari only supports the deprecated API.
      media.addListener(onSystemChange);
    }
  }

  const onStorage = (event: StorageEvent) => {
    if (event.key === THEME_STORAGE_KEY || event.key === null) {
      applyTheme(getStoredPreference());
    }
  };
  safely(() => window.addEventListener("storage", onStorage), undefined);

  const stop = () => {
    if (media) {
      if (typeof media.removeEventListener === "function") {
        media.removeEventListener("change", onSystemChange);
      } else if (typeof media.removeListener === "function") {
        media.removeListener(onSystemChange);
      }
    }
    safely(() => window.removeEventListener("storage", onStorage), undefined);
    if (stopInit === stop) {
      stopInit = null;
    }
  };
  stopInit = stop;
  return stop;
}
