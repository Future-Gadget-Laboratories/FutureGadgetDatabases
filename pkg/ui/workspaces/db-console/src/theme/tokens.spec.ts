// Copyright 2026 Future Gadget Laboratories.
//
// Licensed under the Apache License, Version 2.0. See licenses/APL.txt.

import { existsSync, readFileSync } from "fs";
import { resolve } from "path";

import { paletteInventory } from "./paletteInventory";

const read = (path: string): string => readFileSync(resolve(path), "utf8");
// Keep the suffix: colors--secondary-text would otherwise collide and differs in value.
const tokenName = (name: string): string =>
  name === "secondary-text-color"
    ? name
    : name.startsWith("colors--")
    ? name.slice("colors--".length)
    : name.replace(/-color$/, "");

function definitions(source: string, pattern: RegExp): Map<string, string> {
  const result = new Map<string, string>();
  let match: RegExpExecArray | null;
  while ((match = pattern.exec(source)) !== null) {
    expect(result.has(match[1])).toBe(false);
    result.set(match[1], match[2]);
  }
  return result;
}

function variableDefinitions(source: string): Map<string, string> {
  const variables = definitions(
    source,
    /^\$([\w-]+)\s*[:=]\s*(#[\da-fA-F]+|\$[\w-]+)/gm,
  );
  const definitionLines = source.match(/^\s*\$[\w-]+\s*[:=]/gm) || [];
  expect(variables.size).toBe(definitionLines.length);
  return variables;
}

function resolved(
  name: string,
  values: Map<string, string>,
  seen: string[] = [],
): string {
  if (seen.includes(name)) throw new Error(`Cyclic color reference: ${name}`);
  const value = values.get(name);
  if (!value) throw new Error(`Missing color: ${name}`);
  const reference = value.match(
    /^(?:\$([\w-]+)|var\(--fgdb-color-([\w-]+)\))$/,
  );
  if (reference)
    return resolved(reference[1] || reference[2], values, [...seen, name]);
  if (!/^#[0-9a-f]+$/i.test(value)) throw new Error(`Invalid color: ${value}`);
  return value.toLowerCase();
}

const byName = (a: string, b: string): number => a.localeCompare(b);

function darkBlock(source: string): string {
  const match = source.match(/\[data-theme="dark"\]\s*\{([^}]*)\}/);
  expect(match).not.toBeNull();
  return match[1];
}

function darkDefinitions(source: string): Map<string, string> {
  return definitions(
    darkBlock(source),
    /--fgdb-color-([\w-]+)\s*:\s*([^;\s]+)\s*;/g,
  );
}

// WCAG 2.x relative luminance and contrast ratio for #rrggbb values.
function luminance(hex: string): number {
  const [r, g, b] = [1, 3, 5].map(index => {
    const channel = parseInt(hex.slice(index, index + 2), 16) / 255;
    return channel <= 0.03928
      ? channel / 12.92
      : ((channel + 0.055) / 1.055) ** 2.4;
  });
  return 0.2126 * r + 0.7152 * g + 0.0722 * b;
}

function contrast(foreground: string, background: string): number {
  const [lighter, darker] = [luminance(foreground), luminance(background)].sort(
    (a, b) => b - a,
  );
  return (lighter + 0.05) / (darker + 0.05);
}

test("tokens match the light palette", () => {
  const colors = read("src/components/core/colors.styl");
  const source = read("src/theme/tokens.css");
  const variables = variableDefinitions(`${colors}\n${paletteInventory}`);
  // Check the mirror against the live palette whenever the live palette is available.
  const livePalette = "styl/base/palette.styl";
  const hasLivePalette = existsSync(resolve(livePalette));
  // Under Bazel the palette is a declared input, so a missing file is a failure, not a skip.
  if (process.env.BAZEL_TARGET) expect(hasLivePalette).toBe(true);
  if (hasLivePalette) {
    expect(variableDefinitions(paletteInventory)).toEqual(
      variableDefinitions(read(livePalette)),
    );
  }
  const root = source.match(/:root\s*\{([^}]*)\}/);
  expect(root).not.toBeNull();
  const tokens = definitions(
    root[1],
    /--fgdb-color-([\w-]+)\s*:\s*([^;\s]+)\s*;/g,
  );
  expect(variables.size).toBeGreaterThan(0);
  // db-console-only tokens have no cluster-ui palette variable, so they are allowed in :root.
  const consoleOnly = new Set(["on-dark", "on-dark-muted", "muted-label"]);
  const paletteTokens = Array.from(tokens.keys()).filter(
    name => !consoleOnly.has(name),
  );
  expect(paletteTokens.sort((a, b) => a.localeCompare(b))).toEqual(
    Array.from(new Set(Array.from(variables.keys(), tokenName))).sort((a, b) =>
      a.localeCompare(b),
    ),
  );
  variables.forEach((_value, name) => {
    expect(resolved(tokenName(name), tokens)).toEqual(
      resolved(name, variables),
    );
  });
  expect(root[1]).toMatch(/color-scheme:\s*light;/);
});

test("dark block redefines exactly the :root token names", () => {
  const source = read("src/theme/tokens.css");
  const root = source.match(/:root\s*\{([^}]*)\}/);
  expect(root).not.toBeNull();
  const tokens = definitions(
    root[1],
    /--fgdb-color-([\w-]+)\s*:\s*([^;\s]+)\s*;/g,
  );
  const dark = darkDefinitions(source);
  expect(darkBlock(source)).toMatch(/color-scheme:\s*dark;/);
  expect(Array.from(dark.keys()).sort(byName)).toEqual(
    Array.from(tokens.keys()).sort(byName),
  );
  dark.forEach((_value, name) => {
    expect(resolved(name, dark)).toMatch(/^#[0-9a-f]{6,8}$/);
  });
});

const clusterUiTokens = "../cluster-ui/src/core/tokens.scss";
// Bazel's jest data only includes src/**, so this comparison runs only in a checkout.
(existsSync(resolve(clusterUiTokens)) ? test : test.skip)(
  "shared dark tokens resolve to the same colors as cluster-ui",
  () => {
    const local = darkDefinitions(read("src/theme/tokens.css"));
    const shared = darkDefinitions(read(clusterUiTokens));
    const names = Array.from(local.keys()).filter(name => shared.has(name));
    expect(names).toEqual(
      expect.arrayContaining(["title", "button-border", "chip-blue"]),
    );
    names.forEach(name => {
      expect(resolved(name, local)).toEqual(resolved(name, shared));
    });
  },
);

test("dark text and borders meet WCAG contrast", () => {
  const dark = darkDefinitions(read("src/theme/tokens.css"));
  const value = (name: string) => resolved(name, dark);
  const background = value("background");
  const surface = value("white");
  const text = [
    "title",
    "primary-text",
    "secondary-text",
    "body",
    "text",
    "headings",
    "link",
    "main-blue",
    "blue",
  ];
  text.forEach(name => {
    expect(contrast(value(name), background)).toBeGreaterThanOrEqual(4.5);
    expect(contrast(value(name), surface)).toBeGreaterThanOrEqual(4.5);
  });
  ["button-border", "checkbox-border"].forEach(name => {
    expect(contrast(value(name), background)).toBeGreaterThanOrEqual(3);
  });
});
