import type { RowData } from "@tanstack/react-table";
import { SearchIcon } from "lucide-react";

import { InputGroup, InputGroupAddon, InputGroupInput } from "#/components/ui/input-group";
import type { DataTable } from "./use-data-table";

export function DataTableSearch<TData extends RowData>({
  table,
  placeholder,
  value,
  onValueChange,
}: {
  table: DataTable<TData>;
  placeholder: string;
  value?: string;
  onValueChange?: (value: string) => void;
}) {
  const server = onValueChange !== undefined;

  return (
    <InputGroup className="h-9 w-full sm:w-64">
      <InputGroupAddon>
        <SearchIcon />
      </InputGroupAddon>
      <InputGroupInput
        type="search"
        aria-label={server ? placeholder : `${placeholder} on this page`}
        placeholder={placeholder}
        value={server ? (value ?? "") : String(table.state.globalFilter ?? "")}
        onChange={(event) =>
          server ? onValueChange(event.target.value) : table.setGlobalFilter(event.target.value)
        }
      />
    </InputGroup>
  );
}
