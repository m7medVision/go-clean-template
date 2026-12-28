// @vitest-environment happy-dom
import { screen } from "@testing-library/react";
import { describe, expect, it } from "vite-plus/test";

import { renderRoute } from "#/testing/render";

describe("a missing page", () => {
  it("names the tab after the page", async () => {
    renderRoute("/no-such-page");

    await screen.findByRole("heading", { name: "Page not found" });
    expect(document.title).toBe("Page not found · Go Clean Template");
  });
});
