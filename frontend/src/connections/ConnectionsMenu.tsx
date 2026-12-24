import { useEffect, useRef } from "react";
import { Button, Dialog, DialogTrigger, Popover } from "react-aria-components";
import type { ConnectionsApi } from "./api";
import { ChatGPTRow } from "./ChatGPTRow";
import { ChatGPTSignOutNotice } from "./ChatGPTSignOutNotice";
import { ChatGPTWelcome } from "./ChatGPTWelcome";
import { ContinueWithChatGPT } from "./ContinueWithChatGPT";
import { useConnections } from "./useConnections";

const label = "Account and connections";
const secondaryButton =
  "rounded-md bg-surface-muted px-4 py-2 text-sm font-medium outline-none data-[focus-visible]:ring-2 data-[focus-visible]:ring-accent data-[hovered]:opacity-80";

export function ConnectionsMenu({ api }: { api: ConnectionsApi }) {
  const {
    connections,
    listing,
    signIn,
    signOut,
    retryListing,
    refreshListing,
    connectChatGPT,
    cancelSignIn,
    signOutChatGPT,
    acknowledgeWelcome,
  } = useConnections(api);

  const dialog = useRef<HTMLElement>(null);
  useEffect(() => {
    // A pressed button that leaves the menu takes the focus with it, and the
    // next Tab would then close the menu.
    if (document.activeElement === document.body) {
      dialog.current?.focus();
    }
  }, [listing, signIn.kind, signOut.kind]);

  const welcome = connections.find(
    (connection) => connection.chatgpt?.welcomePending === true,
  );
  const needsChatGPT =
    listing === "loaded" &&
    !connections.some(
      (connection) =>
        connection.provider === "chatgpt" && connection.status === "connected",
    );

  return (
    <>
      <DialogTrigger
        onOpenChange={(isOpen) => {
          if (isOpen) {
            refreshListing();
          }
        }}
      >
        <Button
          aria-label={label}
          className="flex size-8 items-center justify-center rounded-full bg-surface-muted text-sm font-medium outline-none data-[focus-visible]:ring-2 data-[focus-visible]:ring-accent data-[hovered]:opacity-80"
        >
          <span aria-hidden="true">●</span>
        </Button>
        <Popover
          placement="bottom end"
          className="w-72 rounded-lg border border-border bg-surface p-3 shadow-lg"
        >
          <Dialog
            ref={dialog}
            aria-label={label}
            className="flex flex-col gap-2 outline-none"
          >
            <ul className="divide-y divide-border">
              {connections.map((connection) => (
                <ChatGPTRow
                  key={connection.id}
                  connection={connection}
                  isSigningOut={signOut.kind === "running"}
                  onSignOut={() => void signOutChatGPT(connection.id)}
                />
              ))}
            </ul>
            {listing === "failed" && (
              <div className="flex flex-col gap-2">
                <p role="alert" className="text-sm text-content">
                  The connections could not be read.
                </p>
                <Button onPress={retryListing} className={secondaryButton}>
                  Try again
                </Button>
              </div>
            )}
            {signIn.kind === "waiting" ? (
              <div className="flex flex-col gap-2">
                <p className="text-sm text-content-muted">
                  Waiting for you in the browser…
                </p>
                <Button
                  onPress={() => void cancelSignIn()}
                  className={secondaryButton}
                >
                  Cancel
                </Button>
              </div>
            ) : (
              needsChatGPT && (
                <ContinueWithChatGPT onPress={() => void connectChatGPT()} />
              )
            )}
            <ChatGPTSignOutNotice signOut={signOut} />
            {signIn.kind === "failed" && (
              <p role="alert" className="text-sm text-content">
                {signIn.message}
              </p>
            )}
          </Dialog>
        </Popover>
      </DialogTrigger>
      <ChatGPTWelcome
        isOpen={welcome !== undefined}
        onDismiss={() => {
          if (welcome) {
            void acknowledgeWelcome(welcome.id);
          }
        }}
      />
    </>
  );
}
