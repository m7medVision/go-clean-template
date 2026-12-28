import { useSuspenseQuery } from "@tanstack/react-query";
import { createFileRoute } from "@tanstack/react-router";

import { DataTable } from "#/components/data-table/data-table";
import { DataTablePagination } from "#/components/data-table/pagination";
import { DataTableSearch } from "#/components/data-table/search";
import { useDataTable } from "#/components/data-table/use-data-table";
import { DataTableViewOptions } from "#/components/data-table/view-options";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "#/components/ui/select";
import { adminTaskColumns } from "#/tasks/admin-columns";
import { AllTasksError } from "#/tasks/admin-error";
import { allTasksQuery } from "#/tasks/api";
import { type TaskStatus, isTaskStatus, statusLabel, statuses } from "#/tasks/status";

const _pageSize = 10;
const _allStatuses = "all";

type AllTasksSearch = { status?: TaskStatus; page?: number };

const listQuery = ({ status, page = 1 }: AllTasksSearch) =>
  allTasksQuery({ status, limit: _pageSize, offset: (page - 1) * _pageSize });

export const Route = createFileRoute("/_authed/admin/tasks")({
  staticData: { title: "All tasks" },
  validateSearch: (search: Record<string, unknown>): AllTasksSearch => {
    const page = Number(search.page);

    return {
      status: isTaskStatus(search.status) ? search.status : undefined,
      page: Number.isInteger(page) && page > 1 ? page : undefined,
    };
  },
  loaderDeps: ({ search }) => search,
  loader: ({ context, deps }) => context.queryClient.ensureQueryData(listQuery(deps)),
  component: AllTasks,
  errorComponent: AllTasksError,
});

function AllTasks() {
  const search = Route.useSearch();
  const navigate = Route.useNavigate();
  const { data } = useSuspenseQuery(listQuery(search));

  const table = useDataTable({
    data: data.allTasks.tasks,
    columns: adminTaskColumns,
    getRowId: (task) => task.id,
    pagination: {
      pageIndex: (search.page ?? 1) - 1,
      pageSize: _pageSize,
      rowCount: data.allTasks.total,
      onPageChange: (pageIndex) =>
        void navigate({
          search: (prev) => ({ ...prev, page: pageIndex > 0 ? pageIndex + 1 : undefined }),
        }),
    },
  });

  return (
    <div className="space-y-8">
      <div>
        <h1 className="text-3xl font-semibold tracking-tight">All tasks</h1>
        <p className="mt-1 text-muted-foreground">Every user's tasks. Visible to admins only.</p>
      </div>

      <div className="space-y-4">
        <div className="flex flex-wrap items-center gap-3">
          <DataTableSearch table={table} placeholder="Search tasks" />
          <Select
            value={search.status ?? _allStatuses}
            onValueChange={(value) =>
              void navigate({
                search: { status: isTaskStatus(value) ? value : undefined, page: undefined },
              })
            }
          >
            <SelectTrigger className="h-9 w-40" aria-label="Filter by status">
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value={_allStatuses}>All statuses</SelectItem>
              {statuses.map((status) => (
                <SelectItem key={status} value={status}>
                  {statusLabel[status]}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
          <DataTableViewOptions table={table} />
        </div>
        <DataTable
          table={table}
          empty={
            table.state.globalFilter
              ? "No tasks on this page match your search."
              : search.status
                ? `No tasks are ${statusLabel[search.status].toLowerCase()}.`
                : "No user has a task yet."
          }
        />
        <DataTablePagination table={table} />
      </div>
    </div>
  );
}
