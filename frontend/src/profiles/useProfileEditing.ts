import { useState } from "react";
import { errorMessage } from "../errorMessage";
import type { Profile, ProfilesApi } from "./api";
import { useProfiles } from "./useProfiles";

export type ProfileEditing = ReturnType<typeof useProfileEditing>;

/** Keeps what is not saved of each profile while the user looks at another one or another tab. */
export function useProfileEditing(api: ProfilesApi) {
  const { list, failure: listFailure, reload, show } = useProfiles(api);
  const [openId, setOpenId] = useState<string | null>(null);
  const [drafts, setDrafts] = useState<Partial<Record<string, Profile>>>({});
  const [failure, setFailure] = useState<string | null>(null);

  const profiles = list?.profiles ?? [];
  const saved =
    profiles.find(({ id }) => id === openId) ??
    profiles.find(({ id }) => id === list?.selected);
  const draft = saved && drafts[saved.id];

  const attempt = async (action: () => Promise<void>) => {
    setFailure(null);
    try {
      await action();
    } catch (error) {
      setFailure(errorMessage(error, "That could not be done. Try again."));
    }
  };

  const dropDraft = (id: string, only?: Profile) => {
    setDrafts((current) =>
      only && current[id] !== only ? current : { ...current, [id]: undefined },
    );
  };

  const add = (create: () => Promise<Profile | null>) =>
    attempt(async () => {
      const created = await create();
      if (created) {
        await reload();
        setOpenId(created.id);
      }
    });

  return {
    profiles,
    isLoaded: list !== null,
    failure: failure ?? listFailure,
    profile: draft ?? saved,
    hasDraft: draft !== undefined,
    reload,
    open: (id: string) => {
      setFailure(null);
      setOpenId(id);
    },
    edit: (profile: Profile) => {
      setDrafts((current) => ({ ...current, [profile.id]: profile }));
    },
    save: (profile: Profile) =>
      attempt(async () => {
        await api.save(profile);
        show(profile);
        // Anything typed while this was saving is still not saved.
        dropDraft(profile.id, profile);
        await reload();
      }),
    remove: (id: string) =>
      attempt(async () => {
        await api.delete(id);
        await reload();
        dropDraft(id);
      }),
    create: () => add(() => api.create()),
    duplicate: (id: string) => add(() => api.duplicate(id)),
    importFile: () => add(() => api.importFile()),
    exportFile: (id: string) => attempt(() => api.exportFile(id)),
  };
}
