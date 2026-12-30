// Copyright 2026 Future Gadget Laboratories.
//
// Licensed under the Apache License, Version 2.0. See licenses/APL.txt.

import { readFileSync } from "fs";
import { resolve } from "path";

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
    /^\$([\w-]+)\s*[:=]\s*(#[\da-fA-F]+|\$[\w-]+|var\(--fgdb-color-[\w-]+\))/gm,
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

test("tokens match the light palette and dark block mirrors token names", () => {
  const colors = read("src/core/colors.module.scss");
  const palette = read("src/core/palette.module.scss");
  const source = read("src/core/tokens.scss");
  const variables = variableDefinitions(`${colors}\n${palette}`);
  const root = source.match(/:root\s*\{([^}]*)\}/);
  expect(root).not.toBeNull();
  const tokens = definitions(
    root[1],
    /--fgdb-color-([\w-]+)\s*:\s*([^;\s]+)\s*;/g,
  );
  expect(variables.size).toBeGreaterThan(0);
  expect(Array.from(tokens.keys()).sort((a, b) => a.localeCompare(b))).toEqual(
    Array.from(new Set(Array.from(variables.keys(), tokenName))).sort((a, b) =>
      a.localeCompare(b),
    ),
  );
  variables.forEach((_value, name) => {
    expect(resolved(tokenName(name), tokens)).toEqual(
      resolved(name, new Map([...tokens, ...variables])),
    );
  });
  const lightPalette: Record<string, string> = {
    white: "#ffffff",
    "neutral-0": "#ffffff",
    "neutral-1": "#f5f7fa",
    "neutral-2": "#e7ecf3",
    "neutral-3": "#d6dbe7",
    "neutral-4": "#c0c6d9",
    "neutral-5": "#7e89a9",
    "neutral-6": "#475872",
    "neutral-7": "#394455",
    "neutral-8": "#242a35",
    "neutral-9": "#060c12",
    "neutral-10": "#0c1628",
    "neutral-11": "#c4c4c4",
    "primary-blue-1": "#e0eefb",
    "primary-blue-2": "#74bdfd",
    "primary-blue-3": "#0055ff",
    "primary-blue-4": "#005fb3",
    "primary-blue-5": "#00294d",
    "primary-blue-6": "#89b0ff",
    "primary-blue-7": "#b6ceff",
    "primary-blue-8": "#deebff",
    "primary-blue-alert": "#e1ecff",
    "primary-green-0": "#daf8d4",
    "primary-green-1": "#b4f1aa",
    "primary-green-2": "#76de49",
    "primary-green-3": "#37a806",
    "primary-green-4": "#237300",
    "primary-green-5": "#123d00",
    "primary-purple-2": "#cbbcfc",
    "primary-purple-3": "#6933ff",
    "info-4": "#0037a5",
    "functional-purple-1": "#cec0f2",
    "functional-purple-2": "#8c6be1",
    "functional-purple-3": "#8c6be1",
    "functional-purple-4": "#8c6be1",
    "functional-purple-5": "#190033",
    "functional-purple-6": "#542abd",
    "functional-red-1": "#ffe5e8",
    "functional-red-2": "#ff808c",
    "functional-red-3": "#ff3b4e",
    "functional-red-4": "#c32534",
    "functional-red-5": "#99000f",
    "functional-yellow-1": "#fff4c8",
    "functional-yellow-2": "#ffe066",
    "functional-yellow-3": "#ffcd02",
    "functional-yellow-4": "#cca300",
    "functional-yellow-5": "#655b04",
    "functional-orange-1": "#fef1da",
    "functional-orange-2": "#ffd099",
    "functional-orange-3": "#ffa53b",
    "functional-orange-4": "#b26000",
    "functional-orange-5": "#764205",
  };
  Object.entries(lightPalette).forEach(([name, value]) => {
    expect(resolved(name, tokens)).toBe(value);
  });
  expect(root[1]).toMatch(/color-scheme:\s*light;/);
  const darkBlock = source.match(/\[data-theme="dark"\]\s*\{([^}]*)\}/);
  expect(darkBlock).not.toBeNull();
  expect(darkBlock[1]).toMatch(/color-scheme:\s*dark;/);
  const dark = definitions(
    darkBlock[1],
    /--fgdb-color-([\w-]+)\s*:\s*([^;\s]+)\s*;/g,
  );
  // Parity: dark redefines exactly the tokens defined on :root, no more, no less.
  expect(Array.from(dark.keys()).sort((a, b) => a.localeCompare(b))).toEqual(
    Array.from(tokens.keys()).sort((a, b) => a.localeCompare(b)),
  );
  // Every dark value resolves to a hex color through the dark block.
  dark.forEach((_value, name) => {
    expect(resolved(name, dark)).toMatch(/^#[0-9a-f]+$/);
  });
});
