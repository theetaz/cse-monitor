import { Component, type ErrorInfo, type ReactNode } from "react";
import { AlertTriangle, RotateCcw } from "lucide-react";
import { t } from "@/lib/i18n";

interface Props {
  children: ReactNode;
  resetKey?: string;
}

interface State {
  hasError: boolean;
  message: string;
}

/**
 * Terminal-grade ErrorBoundary ensuring a runtime edge case inside any desk or chart
 * never produces an unrecoverable blank white screen.
 */
export class ErrorBoundary extends Component<Props, State> {
  state: State = { hasError: false, message: "" };

  static getDerivedStateFromError(error: Error): State {
    return { hasError: true, message: error?.message || t("shell.err.unexpected") };
  }

  componentDidCatch(error: Error, info: ErrorInfo) {
    console.error("[CSE Monitor ErrorBoundary]", error, info.componentStack);
  }

  componentDidUpdate(prevProps: Props) {
    if (this.state.hasError && prevProps.resetKey !== this.props.resetKey) {
      this.setState({ hasError: false, message: "" });
    }
  }

  render() {
    if (this.state.hasError) {
      return (
        <div className="flex h-full w-full items-center justify-center p-6">
          <div className="max-w-md border border-rose-500/40 bg-card p-4 font-mono text-xs">
            <div className="flex items-center gap-2 font-bold text-rose-500">
              <AlertTriangle className="h-4 w-4" />
              <span>{t("shell.err.title")}</span>
            </div>
            <p className="mt-2 text-muted-foreground">{this.state.message}</p>
            <button
              type="button"
              onClick={() => this.setState({ hasError: false, message: "" })}
              className="mt-3 inline-flex items-center gap-1.5 border border-amber-500/50 bg-amber-500/15 px-3 py-1 font-semibold text-amber-500 hover:bg-amber-500/25 cursor-pointer"
            >
              <RotateCcw className="h-3 w-3" />{" "}{t("shell.err.recover")}</button>
          </div>
        </div>
      );
    }
    return this.props.children;
  }
}
