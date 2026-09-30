import { Compass, ShieldAlert, TriangleAlert } from "lucide-react";
import { Component, type ErrorInfo, type ReactNode } from "react";
import { Link, isRouteErrorResponse, useRouteError } from "react-router-dom";
import { ApiError } from "@/api/client";
import { Button } from "@/components/ui/button";

function ErrorPanel({
  icon: Icon,
  title,
  body,
  detail,
}: {
  icon: typeof Compass;
  title: string;
  body: ReactNode;
  detail?: string;
}) {
  return (
    <div className="flex min-h-[50vh] flex-col items-center justify-center gap-4 px-4 text-center">
      <div className="flex size-14 items-center justify-center rounded-2xl bg-primary/10 text-primary">
        <Icon className="size-7" aria-hidden="true" />
      </div>
      <div className="space-y-1">
        <h1 className="text-xl font-semibold">{title}</h1>
        <p className="max-w-md text-sm text-muted-foreground">{body}</p>
        {detail && <p className="font-mono text-xs text-muted-foreground">{detail}</p>}
      </div>
      <Button asChild variant="outline">
        <Link to="/">Go to the start</Link>
      </Button>
    </div>
  );
}

export function NotFound() {
  return (
    <ErrorPanel
      icon={Compass}
      title="Page not found"
      body="This page doesn't exist, or it moved."
    />
  );
}

export function Forbidden({ message }: { message?: string }) {
  return (
    <ErrorPanel
      icon={ShieldAlert}
      title="You can't open this"
      body={message ?? "Your role doesn't include this. Ask an admin of your organization."}
    />
  );
}

/** A route's errorElement: 404s, 403s, and anything that went wrong. */
export function RouteError() {
  const err = useRouteError();
  if (isRouteErrorResponse(err) && err.status === 404) return <NotFound />;
  if (err instanceof ApiError) {
    if (err.status === 404) return <NotFound />;
    if (err.status === 403) return <Forbidden message={err.message} />;
  }
  return (
    <ErrorPanel
      icon={TriangleAlert}
      title="Something went wrong"
      body="Reload the page. If it keeps happening, contact support with the reference below."
      detail={
        err instanceof ApiError ? err.requestId : err instanceof Error ? err.message : undefined
      }
    />
  );
}

/** Catches render errors outside the router (the router has RouteError). */
export class ErrorBoundary extends Component<{ children: ReactNode }, { failed: boolean }> {
  state = { failed: false };

  static getDerivedStateFromError() {
    return { failed: true };
  }

  componentDidCatch(error: Error, info: ErrorInfo) {
    console.error(error, info.componentStack);
  }

  render() {
    if (this.state.failed) {
      return (
        <div className="flex min-h-svh items-center justify-center p-6 text-center">
          <div className="space-y-3">
            <h1 className="text-xl font-semibold">Something went wrong</h1>
            <Button onClick={() => window.location.reload()}>Reload</Button>
          </div>
        </div>
      );
    }
    return this.props.children;
  }
}
