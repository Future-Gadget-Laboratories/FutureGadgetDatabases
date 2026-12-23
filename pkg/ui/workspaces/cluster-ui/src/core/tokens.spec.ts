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
      resolved(name, variables),
    );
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
