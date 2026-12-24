import { useEffect, useRef } from "react";
import type { ReactNode, Ref } from "react";
import { Button } from "react-aria-components";
import { ChatGPTLogo } from "./ChatGPTLogo";
import { ContinueWithChatGPT } from "./ContinueWithChatGPT";
import type { ConnectionsState } from "./useConnections";

export function ChatGPTPlanBar({ state }: { state: ConnectionsState }) {
  const { listing, signIn, usagePage } = state;
  const action = useRef<HTMLButtonElement>(null);
  const shown = useRef({ listing, signIn: signIn.kind });
  useEffect(() => {
    const before = shown.current;
    shown.current = { listing, signIn: signIn.kind };
    const isReplaced =
      before.listing !== listing || before.signIn !== signIn.kind;
    // The pressed button leaves the screen and takes the focus with it. The
    // first listing replaces no button, so it must not take the focus.
    if (
      isReplaced &&
      before.listing !== "loading" &&
      document.activeElement === document.body
    ) {
      action.current?.focus();
    }
  }, [listing, signIn.kind]);

  if (listing === "loading") {
    return null;
  }
  return (
    <footer
      aria-label="ChatGPT plan"
      className="flex flex-col gap-2 border-t border-border px-4 py-2 text-sm"
    >
      <Status state={state} action={action} />
      {signIn.kind === "failed" && <p role="alert">{signIn.message}</p>}
      {usagePage === "failed" && (
        <p role="alert">
          The browser could not be opened. Go to chatgpt.com/settings/usage.
        </p>
      )}
    </footer>
  );
}

const secondaryButton =
  "rounded-md bg-surface-muted px-4 py-2 font-medium outline-none data-[focus-visible]:ring-2 data-[focus-visible]:ring-accent data-[hovered]:opacity-80";

interface StatusProps {
  state: ConnectionsState;
  action: Ref<HTMLButtonElement>;
}

function Status({ state, action }: StatusProps) {
  const { chatgpt, listing, signIn } = state;
  if (signIn.kind === "waiting") {
    return (
      <Row>
        <span className="text-content-muted">
          Waiting for you in the browser…
        </span>
        <Button
          ref={action}
          onPress={() => void state.cancelSignIn()}
          className={secondaryButton}
        >
          Cancel
        </Button>
      </Row>
    );
  }
  if (listing === "failed") {
    return (
      <Row>
        <span role="alert">The connections could not be read.</span>
        <Button
          ref={action}
          onPress={state.refreshListing}
          className={secondaryButton}
        >
          Try again
        </Button>
      </Row>
    );
  }
  if (chatgpt?.status !== "connected") {
    return (
      <Row>
        <span>
          {chatgpt
            ? "ChatGPT needs you to sign in"
            : "Use your ChatGPT plan to translate"}
        </span>
        <div className="shrink-0">
          <ContinueWithChatGPT
            ref={action}
            onPress={() => void state.connectChatGPT()}
          />
        </div>
      </Row>
    );
  }
  if (chatgpt.chatgpt?.planUsage !== "enabled") {
    return (
      <Row>
        <span>ChatGPT plan usage is off</span>
        <div className="shrink-0">
          <ContinueWithChatGPT
            ref={action}
            onPress={() => void state.enableChatGPTPlanUsage()}
          />
        </div>
      </Row>
    );
  }
  return (
    <Row>
      <span className="flex items-center gap-2">
        <ChatGPTLogo on="surface" />
        Using ChatGPT plan
      </span>
      <Button
        ref={action}
        onPress={() => void state.manageUsage()}
        className="rounded-sm text-accent outline-none data-[focus-visible]:ring-2 data-[focus-visible]:ring-accent data-[hovered]:underline"
      >
        Manage usage
      </Button>
    </Row>
  );
}

function Row({ children }: { children: ReactNode }) {
  return (
    <div className="flex min-h-9 items-center justify-between gap-2">
      {children}
    </div>
  );
}
