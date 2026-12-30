// Copyright 2026 Future Gadget Laboratories.
//
// Licensed under the Apache License, Version 2.0. See licenses/APL.txt.

import React from "react";

import {
  getCurrentTheme,
  ResolvedTheme,
  subscribeToTheme,
  toggleTheme,
} from "./theme";
import "./themeToggle.styl";

/** Header button that switches between light and dark theme. */
export default function ThemeToggle() {
  const [theme, setTheme] = React.useState<ResolvedTheme>(getCurrentTheme);

  React.useEffect(() => {
    // Catch a change made between the first render and this subscription.
    setTheme(getCurrentTheme());
    return subscribeToTheme(setTheme);
  }, []);

  const isDark = theme === "dark";
  // The accessible name stays fixed; aria-pressed carries the state. A changing
  // name would be announced together with "pressed".
  const hint = isDark ? "Switch to light theme" : "Switch to dark theme";

  return (
    <button
      type="button"
      className="theme-toggle"
      aria-pressed={isDark}
      aria-label="Dark theme"
      title={hint}
      onClick={() => toggleTheme()}
    >
      <svg
        className="theme-toggle__icon"
        width="16"
        height="16"
        viewBox="0 0 16 16"
        aria-hidden="true"
        focusable="false"
      >
        <path
          fill="currentColor"
          d="M9.6 1.2a6.8 6.8 0 1 0 5.2 10.9A5.6 5.6 0 0 1 9.6 1.2z"
        />
      </svg>
    </button>
  );
}
