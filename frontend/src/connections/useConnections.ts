import { useCallback, useEffect, useState } from "react";
import { errorMessage } from "../errorMessage";
import type { Connection, ConnectionsApi } from "./api";

export type ListingState = "loading" | "loaded" | "failed";

export type SignInState =
  | { kind: "idle" }
  | { kind: "waiting" }
  | { kind: "failed"; message: string };

export type SignOutState =
  | { kind: "idle" }
  | { kind: "running" }
  | { kind: "unconfirmed" }
  | { kind: "failed"; message: string };

const idle: SignInState = { kind: "idle" };

function upsert(connections: Connection[], next: Connection): Connection[] {
  const found = connections.some((connection) => connection.id === next.id);
  if (!found) {
    return [...connections, next];
  }
  return connections.map((connection) =>
    connection.id === next.id ? next : connection,
  );
}

export function useConnections(api: ConnectionsApi) {
  const [connections, setConnections] = useState<Connection[]>([]);
  const [listing, setListing] = useState<ListingState>("loading");
  const [signIn, setSignIn] = useState<SignInState>(idle);
  const [signOut, setSignOut] = useState<SignOutState>({ kind: "idle" });
  const [listAttempt, setListAttempt] = useState(0);

  useEffect(() => {
    let active = true;
    api
      .list()
      .then((listed) => {
        if (active) {
          setConnections(listed);
          setListing("loaded");
        }
      })
      .catch(() => {
        if (active) {
          setListing("failed");
        }
      });
    return () => {
      active = false;
    };
  }, [api, listAttempt]);

  const retryListing = useCallback(() => {
    setListing("loading");
    setListAttempt((current) => current + 1);
  }, []);

  const refreshListing = useCallback(() => {
    if (listing === "loaded") {
      setListAttempt((current) => current + 1);
    }
  }, [listing]);

  const connectChatGPT = useCallback(async () => {
    setSignOut({ kind: "idle" });
    setSignIn({ kind: "waiting" });
    try {
      const outcome = await api.connectChatGPT();
      if (outcome !== "cancelled") {
        setConnections((current) => upsert(current, outcome));
      }
      setSignIn(idle);
    } catch (error) {
      const message = errorMessage(
        error,
        "Sign-in could not be completed. Try again.",
      );
      setSignIn({ kind: "failed", message });
    }
  }, [api]);

  const cancelSignIn = useCallback(async () => {
    try {
      await api.cancelChatGPT();
    } catch {
      // The sign-in is still open, so Cancel stays on screen to press again.
    }
  }, [api]);

  const signOutChatGPT = useCallback(
    async (connectionId: string) => {
      setSignOut({ kind: "running" });
      try {
        const outcome = await api.signOutChatGPT(connectionId);
        setConnections((current) =>
          current.filter((connection) => connection.id !== connectionId),
        );
        // A list requested before the sign-out would bring the account back.
        setListAttempt((current) => current + 1);
        setSignOut({ kind: outcome === "revoked" ? "idle" : "unconfirmed" });
      } catch (error) {
        const message = errorMessage(
          error,
          "Sign-out could not be completed. Try again.",
        );
        setSignOut({ kind: "failed", message });
      }
    },
    [api],
  );

  const acknowledgeWelcome = useCallback(
    async (connectionId: string) => {
      setConnections((current) =>
        current.map((connection) =>
          connection.id === connectionId && connection.chatgpt
            ? {
                ...connection,
                chatgpt: { ...connection.chatgpt, welcomePending: false },
              }
            : connection,
        ),
      );
      try {
        await api.acknowledgeChatGPTWelcome(connectionId);
      } catch {
        // Not saved, so the welcome shows again on the next launch.
      }
    },
    [api],
  );

  return {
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
  };
}
