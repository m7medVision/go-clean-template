import { useQueryErrorResetBoundary } from "@tanstack/react-query";
import { Link, useRouter, type ErrorComponentProps } from "@tanstack/react-router";
import { useEffect } from "react";

import { problemMessage } from "#/api/problem";
import { Button } from "#/components/ui/button";
import { reportError } from "#/lib/error-tracking";
import { pageTitleText } from "#/page-title";

export function RouteError({ error, reset }: Pick<ErrorComponentProps, "error" | "reset">) {
  const router = useRouter({ warn: false });
  const queries = useQueryErrorResetBoundary();

  useEffect(() => reportError(error), [error]);
  useEffect(() => {
    document.title = pageTitleText("Something went wrong");
  }, []);

  const retry = () => {
    queries.reset();
    reset();
    void router.invalidate();
  };

  return (
    <div className="space-y-4">
      <h1 className="text-3xl font-semibold tracking-tight">Something went wrong</h1>
      <p role="alert" className="text-destructive">
        {problemMessage(error, "This page could not be loaded.")}
      </p>
      <Button variant="outline" onClick={retry}>
        Try again
      </Button>
    </div>
  );
}

export function RouteNotFound() {
  useEffect(() => {
    document.title = pageTitleText("Page not found");
  }, []);

  return (
    <div className="space-y-4">
      <h1 className="text-3xl font-semibold tracking-tight">Page not found</h1>
      <p className="text-muted-foreground">There is nothing at this address.</p>
      <Button variant="outline" asChild>
        <Link to="/tasks">Back to your tasks</Link>
      </Button>
    </div>
  );
}
