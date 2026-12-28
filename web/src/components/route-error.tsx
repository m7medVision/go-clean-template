import { useQueryErrorResetBoundary } from "@tanstack/react-query";
import { Link, useRouter, type ErrorComponentProps } from "@tanstack/react-router";
import { useEffect } from "react";

import { problemMessage } from "#/api/problem";
import { auth } from "#/auth/token";
import { Button } from "#/components/ui/button";
import { reportError } from "#/lib/error-tracking";

export function RouteError({ error, reset }: Pick<ErrorComponentProps, "error" | "reset">) {
  const router = useRouter({ warn: false });
  const queries = useQueryErrorResetBoundary();

  useEffect(() => reportError(error), [error]);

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
  const signedIn = Boolean(auth.token());

  return (
    <div className="space-y-4">
      <h1 className="text-3xl font-semibold tracking-tight">Page not found</h1>
      <p className="text-muted-foreground">There is nothing at this address.</p>
      <Button variant="outline" asChild>
        {signedIn ? (
          <Link to="/tasks">Back to your tasks</Link>
        ) : (
          <Link to="/login">Back to sign in</Link>
        )}
      </Button>
    </div>
  );
}
