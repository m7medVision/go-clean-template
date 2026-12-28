// @vitest-environment happy-dom
import { screen } from "@testing-library/react";
import { beforeEach, describe, expect, it } from "vite-plus/test";

import { onRest } from "#/testing/handlers";
import { renderRoute } from "#/testing/render";
import { signInAs } from "#/testing/session";

describe("the profile screen", () => {
  beforeEach(() => {
    signInAs();
    onRest("get", "/v1/passkeys", { passkeys: [] });
  });

  it("names the passkeys section with a heading", async () => {
    renderRoute("/profile");

    expect(await screen.findByRole("heading", { name: "Profile" })).toBeTruthy();
    expect(screen.getByRole("heading", { name: "Passkeys" })).toBeTruthy();
  });
});
