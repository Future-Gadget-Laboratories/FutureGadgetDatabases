// Copyright 2026 Future Gadget Laboratories.
//
// Licensed under the Apache License, Version 2.0. See licenses/APL.txt.

import React from "react";
import { fireEvent, render, screen } from "@testing-library/react";

import ThemeToggle from "./ThemeToggle";
import { THEME_STORAGE_KEY } from "./theme";

const themeAttribute = () =>
  document.documentElement.getAttribute("data-theme");

describe("ThemeToggle", () => {
  beforeEach(() => {
    window.localStorage.clear();
    document.documentElement.removeAttribute("data-theme");
  });

  it("renders a native button that offers the dark theme by default", () => {
    render(<ThemeToggle />);
    const button = screen.getByRole("button", {
      name: "Switch to dark theme",
    });
    expect(button.tagName).toBe("BUTTON");
    expect(button.getAttribute("type")).toBe("button");
    expect(button.getAttribute("aria-pressed")).toBe("false");
  });

  it("toggles the theme, aria-pressed and label on click", () => {
    render(<ThemeToggle />);
    fireEvent.click(
      screen.getByRole("button", { name: "Switch to dark theme" }),
    );

    expect(themeAttribute()).toBe("dark");
    const dark = screen.getByRole("button", {
      name: "Switch to light theme",
    });
    expect(dark.getAttribute("aria-pressed")).toBe("true");

    fireEvent.click(dark);
    expect(themeAttribute()).toBeNull();
    expect(
      screen
        .getByRole("button", { name: "Switch to dark theme" })
        .getAttribute("aria-pressed"),
    ).toBe("false");
  });

  it("persists each click under the storage key", () => {
    render(<ThemeToggle />);
    const button = screen.getByRole("button", {
      name: "Switch to dark theme",
    });
    fireEvent.click(button);
    expect(window.localStorage.getItem(THEME_STORAGE_KEY)).toBe("dark");
    fireEvent.click(button);
    expect(window.localStorage.getItem(THEME_STORAGE_KEY)).toBe("light");
  });

  it("starts in the saved dark theme", () => {
    window.localStorage.setItem(THEME_STORAGE_KEY, "dark");
    render(<ThemeToggle />);
    const button = screen.getByRole("button", {
      name: "Switch to light theme",
    });
    expect(button.getAttribute("aria-pressed")).toBe("true");
  });
});
