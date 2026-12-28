// @vitest-environment happy-dom
import { screen } from "@testing-library/react";
import { beforeEach, describe, expect, it } from "vite-plus/test";

import type { TasksQuery } from "#/graphql/graphql";
import { onOperation, onRest } from "#/testing/handlers";
import { renderRoute } from "#/testing/render";
import { signInAs } from "#/testing/session";

describe("the theme toggle", () => {
  beforeEach(() => {
    localStorage.clear();
    document.documentElement.classList.remove("dark");
    onOperation<TasksQuery>("Tasks", { tasks: { total: 0, tasks: [] } });
  });

  it("switches the signed-in shell to the dark theme", async () => {
    signInAs(["user"]);
    const { user } = renderRoute("/tasks");

    await user.click(await screen.findByRole("button", { name: "Switch to dark theme" }));

    expect(document.documentElement.classList.contains("dark")).toBe(true);
    expect(localStorage.getItem("gct.theme")).toBe("dark");
    expect(screen.getByRole("button", { name: "Switch to light theme" })).toBeTruthy();
  });

  it("is on the sign-in screen", async () => {
    onRest("get", "/v1/auth/oidc", { enabled: false });
    renderRoute("/login");

    expect(await screen.findByRole("button", { name: "Switch to dark theme" })).toBeTruthy();
  });
});
