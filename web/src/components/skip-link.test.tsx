// @vitest-environment happy-dom
import { screen } from "@testing-library/react";
import { beforeEach, describe, expect, it } from "vite-plus/test";

import type { TasksQuery } from "#/graphql/graphql";
import { onOperation } from "#/testing/handlers";
import { renderRoute } from "#/testing/render";
import { signInAs } from "#/testing/session";

describe("the skip link", () => {
  beforeEach(() => {
    signInAs();
    onOperation<TasksQuery>("Tasks", { tasks: { total: 0, tasks: [] } });
  });

  it("is the first tab stop and moves focus to the page content", async () => {
    const { user } = renderRoute("/tasks");
    await screen.findByRole("heading", { name: "Tasks" });

    await user.tab();

    const skip = screen.getByRole("link", { name: "Skip to content" });
    expect(document.activeElement).toBe(skip);

    await user.click(skip);

    expect(document.activeElement).toBe(document.getElementById("content"));
  });
});
