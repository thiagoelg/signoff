import { expect, it } from "vitest";
import { findFile } from "./file-links";

const paths = ["README.md", "docs/README.md", "api/client.go", "web/index.ts", "lib/index.ts"];

it("finds a file by its path or by the end of it", () => {
  expect(findFile("api/client.go", paths)).toEqual({ path: "api/client.go", line: undefined });
  expect(findFile("client.go:70", paths)).toEqual({ path: "api/client.go", line: 70 });
  expect(findFile("./README.md", paths)?.path).toBe("README.md");
});

it("does not guess", () => {
  expect(findFile("index.ts", paths)).toBeUndefined();
  expect(findFile("ient.go", paths)).toBeUndefined();
  expect(findFile("e.g", paths)).toBeUndefined();
});
