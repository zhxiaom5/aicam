/// <reference types="node" />
import { describe, expect, it } from "vitest";
import { readFileSync, readdirSync, statSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";

function sourceFiles(dir: string): string[] {
  return readdirSync(dir).flatMap((entry) => {
    const path = join(dir, entry);
    const stat = statSync(path);
    if (stat.isDirectory()) return sourceFiles(path);
    return /\.(ts|tsx)$/.test(entry) && !entry.endsWith(".test.ts") && !entry.endsWith(".test.tsx") ? [path] : [];
  });
}

describe("production source", () => {
  it("does not import mockData", () => {
    const sourceRoot = join(dirname(fileURLToPath(import.meta.url)), "..");
    const offenders = sourceFiles(sourceRoot).filter((file) => readFileSync(file, "utf8").includes("mockData"));

    expect(offenders).toEqual([]);
  });
});
