// @vitest-environment happy-dom
import { screen } from "@testing-library/react";
import { beforeEach, describe, expect, it } from "vite-plus/test";

import type { AllTasksQuery, AllTasksQueryVariables, TaskStatus } from "#/graphql/graphql";
import { onOperation } from "#/testing/handlers";
import { renderRoute } from "#/testing/render";
import { signInAs } from "#/testing/session";

type Row = AllTasksQuery["allTasks"]["tasks"][number];

const row = (id: string, title: string, status: TaskStatus): Row => ({
  id,
  userId: "550e8400-e29b-41d4-a716-446655440000",
  title,
  status,
  createdAt: "2026-11-08T00:00:00Z",
});

function serve(tasks: Row[]) {
  const asked: AllTasksQueryVariables[] = [];

  onOperation<AllTasksQuery, AllTasksQueryVariables>("AllTasks", (variables) => {
    asked.push(variables);
    const matched = variables.status
      ? tasks.filter((task) => task.status === variables.status)
      : tasks;

    return { allTasks: { total: matched.length, tasks: matched } };
  });

  return asked;
}

describe("the admin tasks screen", () => {
  beforeEach(() => signInAs(["admin", "user"]));

  it("asks the server for tasks of the chosen status", async () => {
    const asked = serve([row("1", "Write the spec", "TODO"), row("2", "Ship it", "DONE")]);
    const { user } = renderRoute("/admin/tasks");
    await screen.findByText("Write the spec");

    await user.click(screen.getByRole("combobox", { name: "Filter by status" }));
    await user.click(await screen.findByRole("option", { name: "Done" }));

    expect(await screen.findByText("Ship it")).toBeTruthy();
    expect(screen.queryByText("Write the spec")).toBeNull();
    expect(asked.at(-1)?.status).toBe("DONE");
  });

  it("opens on the status in the address", async () => {
    const asked = serve([row("1", "Write the spec", "TODO"), row("2", "Ship it", "DONE")]);

    renderRoute("/admin/tasks?status=DONE");

    expect(await screen.findByText("Ship it")).toBeTruthy();
    expect(screen.queryByText("Write the spec")).toBeNull();
    expect(asked.at(-1)?.status).toBe("DONE");
  });
});
