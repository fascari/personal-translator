import { useState } from "react";
import { errorMessage } from "../errorMessage";
import type { Example, Profile, ProfilesApi } from "./api";
import { useProfiles } from "./useProfiles";

export type ProfileEditing = ReturnType<typeof useProfileEditing>;

/** Holds only what was edited, because the main window can add an example meanwhile. */
interface Draft {
  changes: Partial<Profile>;
  /** The saved examples that the edited ones started from. */
  knownExamples: Example[];
}

function hasExample(examples: Example[], { source, result }: Example) {
  return examples.some(
    (example) => example.source === source && example.result === result,
  );
}

function withDraft(saved: Profile, { changes, knownExamples }: Draft): Profile {
  const { examples } = changes;
  if (!examples) {
    return { ...saved, ...changes };
  }
  const added = saved.examples.filter(
    (example) =>
      !hasExample(knownExamples, example) && !hasExample(examples, example),
  );
  return { ...saved, ...changes, examples: [...examples, ...added] };
}

function changesBetween(before: Profile, after: Profile): Partial<Profile> {
  const keys = Object.keys(after) as (keyof Profile)[];
  return Object.fromEntries(
    keys
      .filter((key) => after[key] !== before[key])
      .map((key) => [key, after[key]]),
  );
}

/** Keeps what is not saved of each profile while the user looks at another one or another tab. */
export function useProfileEditing(api: ProfilesApi) {
  const { list, failure: listFailure, reload, show } = useProfiles(api);
  const [openId, setOpenId] = useState<string | null>(null);
  const [drafts, setDrafts] = useState<Partial<Record<string, Draft>>>({});
  const [failure, setFailure] = useState<string | null>(null);

  const profiles = list?.profiles ?? [];
  const saved =
    profiles.find(({ id }) => id === openId) ??
    profiles.find(({ id }) => id === list?.selected);
  const draft = saved && drafts[saved.id];
  const shown = saved && draft ? withDraft(saved, draft) : saved;

  const attempt = async (action: () => Promise<void>) => {
    setFailure(null);
    try {
      await action();
    } catch (error) {
      setFailure(errorMessage(error, "That could not be done. Try again."));
    }
  };

  const dropDraft = (id: string) => {
    setDrafts((current) => ({ ...current, [id]: undefined }));
  };

  const settleDraft = (sent: Draft | undefined, { id, examples }: Profile) => {
    setDrafts((current) => {
      const latest = current[id];
      // Anything typed while this was saving is still not saved.
      return {
        ...current,
        [id]:
          latest && latest !== sent
            ? { ...latest, knownExamples: examples }
            : undefined,
      };
    });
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
    profile: shown,
    hasDraft: draft !== undefined,
    reload,
    open: (id: string) => {
      setFailure(null);
      setOpenId(id);
    },
    edit: (profile: Profile) => {
      if (!saved || !shown) {
        return;
      }
      const changes = changesBetween(shown, profile);
      setDrafts((current) => ({
        ...current,
        [profile.id]: {
          changes: { ...draft?.changes, ...changes },
          knownExamples:
            changes.examples || !draft ? saved.examples : draft.knownExamples,
        },
      }));
    },
    save: (profile: Profile) =>
      attempt(async () => {
        await api.save(profile);
        show(profile);
        settleDraft(draft, profile);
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
