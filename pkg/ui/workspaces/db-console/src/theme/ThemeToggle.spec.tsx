// Copyright 2026 Future Gadget Laboratories.
//
// Licensed under the Apache License, Version 2.0. See licenses/APL.txt.

import React from "react";
import { fireEvent, render, screen } from "@testing-library/react";

import ThemeToggle from "./ThemeToggle";
import { resetThemeStateForTests, THEME_STORAGE_KEY } from "./theme";

const themeAttribute = () =>
  document.documentElement.getAttribute("data-theme");

const darkToggle = () => screen.getByRole("button", { name: "Dark theme" });

describe("ThemeToggle", () => {
  beforeEach(() => {
    window.localStorage.clear();
    resetThemeStateForTests();
    document.documentElement.removeAttribute("data-theme");
  });

  afterEach(() => {
    jest.restoreAllMocks();
  });

  it("renders a native button that is not pressed by default", () => {
    render(<ThemeToggle />);
    const button = darkToggle();
    expect(button.tagName).toBe("BUTTON");
    expect(button.getAttribute("type")).toBe("button");
    expect(button.getAttribute("aria-pressed")).toBe("false");
  });

  it("toggles the theme and aria-pressed on click", () => {
    render(<ThemeToggle />);
    fireEvent.click(darkToggle());

    expect(themeAttribute()).toBe("dark");
    expect(darkToggle().getAttribute("aria-pressed")).toBe("true");

    fireEvent.click(darkToggle());
    expect(themeAttribute()).toBeNull();
    expect(darkToggle().getAttribute("aria-pressed")).toBe("false");
  });

  it("persists each click under the storage key", () => {
    render(<ThemeToggle />);
    fireEvent.click(darkToggle());
    expect(window.localStorage.getItem(THEME_STORAGE_KEY)).toBe("dark");
    fireEvent.click(darkToggle());
    expect(window.localStorage.getItem(THEME_STORAGE_KEY)).toBe("light");
  });

  it("starts pressed in the saved dark theme", () => {
    window.localStorage.setItem(THEME_STORAGE_KEY, "dark");
    render(<ThemeToggle />);
    expect(darkToggle().getAttribute("aria-pressed")).toBe("true");
  });

  it("keeps toggling when storage throws", () => {
    jest.spyOn(Storage.prototype, "getItem").mockImplementation(() => {
      throw new Error("storage denied");
    });
    jest.spyOn(Storage.prototype, "setItem").mockImplementation(() => {
      throw new Error("storage denied");
    });
    render(<ThemeToggle />);
    fireEvent.click(darkToggle());
    expect(themeAttribute()).toBe("dark");
    expect(darkToggle().getAttribute("aria-pressed")).toBe("true");
    fireEvent.click(darkToggle());
    expect(themeAttribute()).toBeNull();
    expect(darkToggle().getAttribute("aria-pressed")).toBe("false");
  });
});
