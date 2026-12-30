import { Button } from "react-aria-components";
import { primaryButton, secondaryButton } from "../translation/buttonStyles";
import type { Update, UpdatesApi } from "./api";
import { useUpdate } from "./useUpdate";

interface Props {
  api: UpdatesApi;
}

export function UpdateNotice({ api }: Props) {
  const update = useUpdate(api);
  const canInstall =
    update.status === "available" || update.status === "install_failed";
  const canDismiss = canInstall || isAnswer(update);

  return (
    // Always here, because VoiceOver announces only a change inside a region it already knows.
    <div role="status">
      {update.status !== "idle" && (
        <section
          aria-label="Software update"
          className="mx-4 mb-3 flex flex-wrap items-center gap-2 rounded-lg border border-border bg-surface-muted p-3 text-sm"
        >
          <p className="min-w-60 flex-1">{describe(update)}</p>
          {update.status === "install_failed" && (
            <Button
              onPress={() => void api.openDownloadPage()}
              className={secondaryButton}
            >
              Open GitHub
            </Button>
          )}
          {canDismiss && (
            <Button
              onPress={() => void api.dismiss()}
              className={secondaryButton}
            >
              {canInstall ? "Later" : "Close"}
            </Button>
          )}
          {canInstall && (
            <Button onPress={() => void api.install()} className={primaryButton}>
              {update.status === "available"
                ? "Update and Restart"
                : "Try again"}
            </Button>
          )}
        </section>
      )}
    </div>
  );
}

function isAnswer({ status }: Update): boolean {
  return status === "current" || status === "check_failed";
}

function describe(update: Exclude<Update, { status: "idle" }>): string {
  switch (update.status) {
    case "checking":
      return "Checking for updates…";
    case "current":
      return `You have the latest version, ${update.version}.`;
    case "available":
      return `Version ${update.version} is available.`;
    case "installing":
      return `Installing version ${update.version}. The app will restart.`;
    case "check_failed":
    case "install_failed":
      return update.message;
  }
}
