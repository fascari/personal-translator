import { act, render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";
import {
  anaVoice,
  fakeConnections,
  fakeFallbacks,
  fakeModels,
  fakeHistory,
  fakeProfiles,
  fakeSettings,
  neutral,
} from "../fakeApis";
import { SettingsView } from "../settings/SettingsView";
import type { Profile, ProfilesApi } from "./api";

type User = ReturnType<typeof userEvent.setup>;

/** Keeps what is saved, as Go does. */
function storedProfiles(overrides: Partial<ProfilesApi> = {}) {
  let stored: Profile[] = [neutral, anaVoice];
  const add = (profile: Profile) => {
    stored = [...stored, profile];
    return Promise.resolve(profile);
  };
  return fakeProfiles({
    list: () => Promise.resolve({ profiles: stored, selected: neutral.id }),
    create: () => add({ ...anaVoice, id: "PROFILE002", name: "New profile" }),
    duplicate: () => add({ ...anaVoice, id: "PROFILE003", name: "Neutral 2" }),
    save: (saved) => {
      stored = stored.map((p) => (p.id === saved.id ? saved : p));
      return Promise.resolve();
    },
    delete: (id) => {
      stored = stored.filter((p) => p.id !== id);
      return Promise.resolve();
    },
    ...overrides,
  });
}

async function openProfiles(user: User, api: ProfilesApi) {
  render(
    <SettingsView
      fallbacks={fakeFallbacks()}
      models={fakeModels()} history={fakeHistory()}
      api={fakeSettings()}
      connections={fakeConnections()}
      profiles={api}
    />,
  );
  await user.click(await screen.findByRole("tab", { name: "Profiles" }));
  await screen.findByRole("listbox", { name: "Profiles" });
}

async function openAna(user: User, api: ProfilesApi) {
  await openProfiles(user, api);
  await user.click(screen.getByRole("option", { name: "Ana's voice" }));
}

function field(name: string) {
  return screen.getByRole("textbox", { name });
}

describe("ProfilesTab", () => {
  it("should show a built-in profile without a way to change it", async () => {
    const user = userEvent.setup();
    await openProfiles(user, storedProfiles());

    expect(field("Name")).toHaveValue("Neutral");
    for (const box of screen.getAllByRole("textbox")) {
      expect(box).toHaveAttribute("readonly");
    }
    for (const name of ["Save", "Delete…", "Add term", "Add example"]) {
      expect(screen.queryByRole("button", { name })).not.toBeInTheDocument();
    }
    expect(screen.getByRole("checkbox")).toBeDisabled();
  });

  it("should save every change at once", async () => {
    const user = userEvent.setup();
    const api = storedProfiles();
    const save = vi.spyOn(api, "save");
    await openAna(user, api);
    expect(screen.getByRole("button", { name: "Save" })).toBeDisabled();

    await user.type(field("Name"), " 2");
    await user.type(field("Audience"), "My team");
    await user.click(screen.getByRole("button", { name: "Add term" }));
    await user.type(field("Term 2, Term"), "reunião");
    await user.type(field("Term 2, Translation"), "sync");
    await user.click(screen.getByRole("button", { name: "Remove Example 1" }));
    await user.click(screen.getByRole("button", { name: /Languages/ }));
    await user.click(
      screen.getByRole("option", { name: "English (US) to Portuguese" }),
    );
    await user.click(
      screen.getByRole("checkbox", { name: "Use only models on this Mac" }),
    );
    await user.click(screen.getByRole("button", { name: "Save" }));

    await waitFor(() => {
      expect(screen.getByRole("button", { name: "Save" })).toBeDisabled();
    });
    expect(save).toHaveBeenCalledExactlyOnceWith({
      ...anaVoice,
      name: "Ana's voice 2",
      audience: "My team",
      sourceLanguage: "en-US",
      targetLanguage: "pt-BR",
      terms: [...anaVoice.terms, { text: "reunião", translation: "sync" }],
      examples: [],
      localOnly: true,
    });
    expect(
      screen.getByRole("option", { name: "Ana's voice 2" }),
    ).toBeInTheDocument();
  });

  describe("when the main window adds an example during an edit", () => {
    const added = { source: "Tô atrasado", result: "Running late" };

    async function openShared(user: User) {
      let stored = anaVoice;
      const listeners: (() => void)[] = [];
      const save = vi.fn((saved: Profile) => {
        stored = saved;
        return Promise.resolve();
      });
      await openAna(
        user,
        fakeProfiles({
          list: () =>
            Promise.resolve({
              profiles: [neutral, stored],
              selected: neutral.id,
            }),
          save,
          onChange: (listener) => {
            listeners.push(listener);
            return () => undefined;
          },
        }),
      );
      const addElsewhere = async () => {
        stored = { ...stored, examples: [...stored.examples, added] };
        await act(() => {
          listeners.forEach((listener) => {
            listener();
          });
          return Promise.resolve();
        });
        await screen.findByDisplayValue(added.source);
      };
      return { save, addElsewhere };
    }

    it("should save the edited field and keep the new example", async () => {
      const user = userEvent.setup();
      const { save, addElsewhere } = await openShared(user);
      await user.type(field("Audience"), "My");

      await addElsewhere();
      await user.type(field("Audience"), " team");
      await user.click(screen.getByRole("button", { name: "Save" }));

      expect(save).toHaveBeenCalledExactlyOnceWith({
        ...anaVoice,
        audience: "My team",
        examples: [...anaVoice.examples, added],
      });
    });

    it("should keep both when the examples were being edited too", async () => {
      const user = userEvent.setup();
      const { save, addElsewhere } = await openShared(user);
      await user.type(field("Example 1, Your translation"), "!");

      await addElsewhere();
      await user.type(field("Example 1, Your translation"), "!");
      await user.click(screen.getByRole("button", { name: "Save" }));

      expect(save).toHaveBeenCalledExactlyOnceWith({
        ...anaVoice,
        examples: [{ source: "Bora almoçar?", result: "Lunch?!!" }, added],
      });
    });

    it("should let the user remove the new example", async () => {
      const user = userEvent.setup();
      const { save, addElsewhere } = await openShared(user);
      await user.type(field("Example 1, Your translation"), "!");
      await addElsewhere();

      await user.click(
        screen.getByRole("button", { name: "Remove Example 2" }),
      );
      await user.click(screen.getByRole("button", { name: "Save" }));

      expect(save).toHaveBeenCalledExactlyOnceWith({
        ...anaVoice,
        examples: [{ source: "Bora almoçar?", result: "Lunch?!" }],
      });
    });
  });

  it("should keep what is not saved while looking elsewhere", async () => {
    const user = userEvent.setup();
    await openAna(user, storedProfiles());
    await user.type(field("Audience"), "My team");

    await user.click(screen.getByRole("option", { name: "Neutral" }));
    expect(field("Audience")).toHaveValue("");
    await user.click(screen.getByRole("tab", { name: "General" }));
    await user.click(screen.getByRole("tab", { name: "Profiles" }));
    await user.click(screen.getByRole("option", { name: "Ana's voice" }));

    expect(field("Audience")).toHaveValue("My team");
    expect(screen.getByText("Not saved yet")).toBeInTheDocument();
  });

  it("should keep a refused change on screen with the reason", async () => {
    const user = userEvent.setup();
    await openAna(
      user,
      storedProfiles({
        save: () => Promise.reject(new Error("It needs a name.")),
      }),
    );

    await user.clear(field("Name"));
    await user.click(screen.getByRole("button", { name: "Save" }));

    expect(await screen.findByRole("alert")).toHaveTextContent(
      "It needs a name.",
    );
    expect(field("Name")).toHaveValue("");
    expect(screen.getByRole("button", { name: "Save" })).toBeEnabled();
  });

  it("should show what was saved even while another change is read", async () => {
    const user = userEvent.setup();
    let announce: () => void = () => undefined;
    let isStuck = false;
    const list = () =>
      isStuck
        ? new Promise<never>(() => undefined)
        : Promise.resolve({
            profiles: [neutral, anaVoice],
            selected: neutral.id,
          });
    await openAna(
      user,
      storedProfiles({
        list,
        save: () => {
          isStuck = true;
          announce();
          return Promise.resolve();
        },
        onChange: (listener) => {
          announce = listener;
          return () => undefined;
        },
      }),
    );
    await user.type(field("Audience"), "My team");

    screen.getByRole("button", { name: "Save" }).focus();
    await user.keyboard("{Enter}");

    expect(field("Audience")).toHaveValue("My team");
    expect(screen.getByRole("button", { name: "Save" })).toBeDisabled();
  });

  it("should keep what is typed while the profile is saved", async () => {
    const user = userEvent.setup();
    let finish: () => void = () => undefined;
    await openAna(
      user,
      storedProfiles({
        save: () =>
          new Promise((resolve) => {
            finish = resolve;
          }),
      }),
    );
    await user.type(field("Audience"), "My");
    await user.click(screen.getByRole("button", { name: "Save" }));

    await user.type(field("Audience"), " team");
    await act(async () => {
      finish();
      await Promise.resolve();
    });

    expect(field("Audience")).toHaveValue("My team");
    expect(screen.getByRole("button", { name: "Save" })).toBeEnabled();
  });

  it("should not lose the focus after a save from the keyboard", async () => {
    const user = userEvent.setup();
    await openAna(user, storedProfiles());
    await user.type(field("Audience"), "My team");

    screen.getByRole("button", { name: "Save" }).focus();
    await user.keyboard("{Enter}");

    await waitFor(() => {
      expect(screen.getByRole("button", { name: "Export…" })).toHaveFocus();
    });
  });

  it("should follow a change made in another window", async () => {
    const user = userEvent.setup();
    let announce: () => void = () => undefined;
    let name = "Ana's voice";
    await openProfiles(
      user,
      storedProfiles({
        list: () =>
          Promise.resolve({
            profiles: [neutral, { ...anaVoice, name }],
            selected: neutral.id,
          }),
        onChange: (listener) => {
          announce = listener;
          return () => undefined;
        },
      }),
    );

    name = "Bia";
    act(announce);

    expect(
      await screen.findByRole("option", { name: "Bia" }),
    ).toBeInTheDocument();
  });

  it("should stop at five examples", async () => {
    const user = userEvent.setup();
    await openAna(user, storedProfiles());
    const add = screen.getByRole("button", { name: "Add example" });

    for (let count = 1; count < 5; count += 1) {
      expect(add).toBeEnabled();
      await user.click(add);
    }

    expect(add).toBeDisabled();
    expect(screen.getByText("5 of 5")).toBeInTheDocument();
  });

  it("should delete only after a confirmation", async () => {
    const user = userEvent.setup();
    const api = storedProfiles();
    const remove = vi.spyOn(api, "delete");
    await openAna(user, api);

    await user.click(screen.getByRole("button", { name: "Delete…" }));
    await user.keyboard("{Escape}");
    expect(remove).not.toHaveBeenCalled();
    await user.click(screen.getByRole("button", { name: "Delete…" }));
    await user.click(
      within(screen.getByRole("alertdialog")).getByRole("button", {
        name: "Delete",
      }),
    );

    await waitFor(() => {
      expect(field("Name")).toHaveValue("Neutral");
    });
    expect(remove).toHaveBeenCalledExactlyOnceWith("PROFILE001");
    expect(screen.getByRole("button", { name: "New" })).toHaveFocus();
  });

  it.each([
    { action: "New", name: "New profile" },
    { action: "Duplicate", name: "Neutral 2" },
  ])("should open the profile that $action made", async ({ action, name }) => {
    const user = userEvent.setup();
    await openProfiles(user, storedProfiles());

    screen.getByRole("button", { name: action }).focus();
    await user.keyboard("{Enter}");

    await waitFor(() => {
      expect(field("Name")).toHaveValue(name);
    });
  });

  it("should say why a file was not imported", async () => {
    const user = userEvent.setup();
    await openProfiles(
      user,
      storedProfiles({
        importFile: () =>
          Promise.reject(new Error("This file is not a profile.")),
      }),
    );

    await user.click(screen.getByRole("button", { name: "Import…" }));

    expect(await screen.findByRole("alert")).toHaveTextContent(
      "This file is not a profile.",
    );
    expect(field("Name")).toHaveValue("Neutral");
  });

  it("should edit terms, examples and local-only from the keyboard", async () => {
    const user = userEvent.setup();
    const api = storedProfiles();
    const save = vi.spyOn(api, "save");
    await openAna(user, api);

    field("Term 1, Term").focus();
    await user.tab();
    expect(field("Term 1, Translation")).toHaveFocus();
    await user.keyboard("release");
    await user.tab();
    expect(screen.getByRole("button", { name: "Remove Term 1" })).toHaveFocus();
    await user.tab();
    expect(screen.getByRole("button", { name: "Add term" })).toHaveFocus();
    await user.tab();
    await user.tab();
    await user.tab();
    await user.keyboard("{Enter}");
    expect(screen.getByRole("button", { name: "Add example" })).toHaveFocus();
    await user.tab();
    expect(
      screen.getByRole("checkbox", { name: "Use only models on this Mac" }),
    ).toHaveFocus();
    await user.keyboard(" ");
    await user.tab();
    await user.tab();
    expect(screen.getByRole("button", { name: "Save" })).toHaveFocus();
    await user.keyboard("{Enter}");

    expect(save).toHaveBeenCalledExactlyOnceWith({
      ...anaVoice,
      terms: [{ text: "deploy", translation: "release" }],
      examples: [],
      localOnly: true,
    });
  });

  it("should keep the focus after one of five examples is removed", async () => {
    const user = userEvent.setup();
    const full = {
      ...anaVoice,
      examples: Array.from({ length: 5 }, () => ({ source: "Oi", result: "Hey" })),
    };
    await openAna(
      user,
      storedProfiles({
        list: () =>
          Promise.resolve({ profiles: [neutral, full], selected: neutral.id }),
      }),
    );

    screen.getByRole("button", { name: "Remove Example 5" }).focus();
    await user.keyboard("{Enter}");

    expect(screen.getByRole("button", { name: "Add example" })).toHaveFocus();
  });

  it("should delete from the keyboard", async () => {
    const user = userEvent.setup();
    const api = storedProfiles();
    const remove = vi.spyOn(api, "delete");
    await openAna(user, api);

    screen.getByRole("button", { name: "Delete…" }).focus();
    await user.keyboard("{Enter}");
    await user.tab();
    await user.tab();
    expect(
      within(screen.getByRole("alertdialog")).getByRole("button", {
        name: "Delete",
      }),
    ).toHaveFocus();
    await user.keyboard("{Enter}");

    expect(remove).toHaveBeenCalledExactlyOnceWith("PROFILE001");
  });

  it("should offer to read the profiles again and keep the focus", async () => {
    const user = userEvent.setup();
    const list = vi
      .fn<ProfilesApi["list"]>()
      .mockRejectedValueOnce(new Error("The profiles could not be read."))
      .mockResolvedValue({ profiles: [neutral], selected: neutral.id });
    render(
      <SettingsView
      fallbacks={fakeFallbacks()}
      models={fakeModels()} history={fakeHistory()}
        api={fakeSettings()}
        connections={fakeConnections()}
        profiles={fakeProfiles({ list })}
      />,
    );
    await user.click(await screen.findByRole("tab", { name: "Profiles" }));

    (await screen.findByRole("button", { name: "Try again" })).focus();
    await user.keyboard("{Enter}");

    await waitFor(() => {
      expect(screen.getByRole("button", { name: "New" })).toHaveFocus();
    });
  });
});
