import { expect, it } from "vitest";
import { avatarSource } from "./avatar";

it("loads only the avatars of Enterprise servers through the local server", () => {
  const separate = "https://avatars.ghe.example/u/7?s=48";
  const shared = "https://ghe.example/avatars/u/7?s=48";
  expect(avatarSource(separate)).toBe(`/api/avatar/ghe.example?url=${encodeURIComponent(separate)}`);
  expect(avatarSource(shared)).toBe(`/api/avatar/ghe.example?url=${encodeURIComponent(shared)}`);
  for (const url of [
    "https://avatars.githubusercontent.com/u/7",
    "https://secure.gravatar.com/avatar/7",
    "data:image/svg+xml,x",
  ]) {
    expect(avatarSource(url)).toBe(url);
  }
});
