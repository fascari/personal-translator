import { Button } from "react-aria-components";
import { ChatGPTLogo } from "./ChatGPTLogo";

export type ChatGPTFailure =
  | "sign_in_required"
  | "not_enabled"
  | "not_allowed"
  | "usage_limit";

interface Props {
  failure: ChatGPTFailure;
  hasAccount: boolean;
  onManageUsage: () => void;
}

const card =
  "flex flex-col items-start gap-2 rounded-lg border border-border bg-surface-muted p-3 text-sm";

export function ChatGPTFailureCard({
  failure,
  hasAccount,
  onManageUsage,
}: Props) {
  if (failure !== "usage_limit") {
    return (
      <p role="alert" className={card}>
        {failureText(failure, hasAccount)}
      </p>
    );
  }
  return (
    <div className={card}>
      <span className="flex items-center gap-2">
        <ChatGPTLogo on="surface" />
        ChatGPT
      </span>
      <div role="alert" className="flex flex-col gap-2">
        <p className="font-semibold">Usage limit reached</p>
        <p>
          Your ChatGPT plan, or the limit set for this app, has been reached.
          Review it in ChatGPT settings.
        </p>
      </div>
      <Button
        onPress={onManageUsage}
        className="rounded-md bg-accent px-4 py-1.5 font-medium text-on-accent outline-none data-[focus-visible]:ring-2 data-[focus-visible]:ring-accent data-[focus-visible]:ring-offset-2 data-[focus-visible]:ring-offset-surface data-[hovered]:opacity-80"
      >
        Manage usage
      </Button>
    </div>
  );
}

function failureText(
  failure: Exclude<ChatGPTFailure, "usage_limit">,
  hasAccount: boolean,
): string {
  switch (failure) {
    case "sign_in_required":
      return hasAccount
        ? "Your ChatGPT session ended. Sign in again to translate."
        : "Sign in to ChatGPT to translate.";
    case "not_enabled":
      return "Turn on ChatGPT plan usage to translate.";
    case "not_allowed":
      return "ChatGPT plan usage isn't available for this account, workspace or region.";
  }
}
