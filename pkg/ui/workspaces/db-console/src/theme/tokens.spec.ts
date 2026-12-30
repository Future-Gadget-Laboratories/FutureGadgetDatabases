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

test("tokens match the light palette and leave dark overrides empty", () => {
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
  const dark = source.match(/\[data-theme="dark"\]\s*\{([^}]*)\}/);
  expect(dark).not.toBeNull();
  expect(dark[1]).not.toMatch(/--[\w-]+\s*:/);
});
