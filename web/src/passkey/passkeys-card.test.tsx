// @vitest-environment happy-dom
import { screen } from "@testing-library/react";
import { beforeEach, describe, expect, it } from "vite-plus/test";

import { onProblem, onRest } from "#/testing/handlers";
import { renderRoute } from "#/testing/render";
import { signInAs } from "#/testing/session";

const passkey = {
  id: "AQIDBA",
  name: "Work laptop",
  created_at: "2026-01-01T00:00:00Z",
  last_used_at: null,
};

function stubPasskeys() {
  Object.defineProperty(globalThis, "PublicKeyCredential", {
    configurable: true,
    value: {
      parseCreationOptionsFromJSON: () => ({}),
      parseRequestOptionsFromJSON: () => ({}),
    },
  });
  Object.defineProperty(navigator, "credentials", {
    configurable: true,
    value: { create: async () => null, get: async () => null },
  });
}

describe("the passkeys card", () => {
  beforeEach(() => {
    signInAs();
    stubPasskeys();
    onRest("get", "/v1/passkeys", { passkeys: [passkey] });
  });

  it("marks the rename name as required", async () => {
    const { user } = renderRoute("/profile");

    await user.click(await screen.findByRole("button", { name: "Actions for Work laptop" }));
    await user.click(await screen.findByRole("menuitem", { name: "Rename" }));

    const name = await screen.findByRole("textbox", { name: "Name required" });
    expect(name.getAttribute("aria-required")).toBe("true");
    expect(screen.getByText("* required")).toBeTruthy();
  });

  it("marks the reauth password as required", async () => {
    onProblem("post", "/v1/passkeys/register/begin", 401, "reauthentication required");
    const { user } = renderRoute("/profile");

    await user.click(await screen.findByRole("button", { name: "Add a passkey" }));
    await user.click(await screen.findByRole("button", { name: "Continue" }));

    expect(await screen.findByRole("heading", { name: "Confirm it’s you" })).toBeTruthy();
    expect(document.querySelector("#password")?.getAttribute("aria-required")).toBe("true");
    expect(screen.getByText("* required")).toBeTruthy();
  });
});
