// @vitest-environment happy-dom
import { screen } from "@testing-library/react";
import { describe, expect, it } from "vite-plus/test";

import { renderRoute } from "#/testing/render";

describe("the register screen", () => {
  it("tells the password rule in the same words the form uses when it fails", async () => {
    const { user } = renderRoute("/register");

    expect(await screen.findByRole("button", { name: "Create account" })).toBeTruthy();
    expect(screen.getByText("Use at least 6 characters.")).toBeTruthy();

    await user.type(screen.getByLabelText(/Username/), "jane");
    await user.type(screen.getByLabelText(/Email address/), "jane@example.com");
    await user.type(screen.getByLabelText(/Password/), "12345");
    await user.click(screen.getByRole("button", { name: "Create account" }));

    expect((await screen.findByRole("alert")).textContent).toContain("Use at least 6 characters.");
  });
});
