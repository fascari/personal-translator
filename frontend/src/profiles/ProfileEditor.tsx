import { CheckboxButton, CheckboxField } from "react-aria-components";
import { OptionSelect } from "../OptionSelect";
import {
  languages,
  nameOf,
  operations,
  otherLanguage,
  tones,
} from "../translation/options";
import { maxExamples } from "./api";
import type { Profile } from "./api";
import { PairsEditor } from "./PairsEditor";
import { ProfileField } from "./ProfileField";

interface Props {
  profile: Profile;
  onChange: (profile: Profile) => void;
}

const directions = languages.map(({ id, name }) => ({
  id,
  name: `${name} to ${nameOf(languages, otherLanguage(id))}`,
}));

export function ProfileEditor({ profile, onChange }: Props) {
  const isReadOnly = profile.isBuiltIn;
  const change = (next: Partial<Profile>) => {
    onChange({ ...profile, ...next });
  };
  return (
    <div className="relative flex min-h-0 flex-1 flex-col gap-4 overflow-y-auto p-1">
      {isReadOnly && (
        <p className="text-sm text-content-muted">
          This profile comes with the app and can't be changed. Duplicate it to
          make your own.
        </p>
      )}
      <ProfileField
        label="Name"
        value={profile.name}
        onChange={(name) => {
          change({ name });
        }}
        isReadOnly={isReadOnly}
      />
      <ProfileField
        label="Description"
        value={profile.description}
        onChange={(description) => {
          change({ description });
        }}
        isReadOnly={isReadOnly}
        description="Only for you. It is not sent to the model."
      />
      <ProfileField
        label="Instructions"
        value={profile.instructions}
        onChange={(instructions) => {
          change({ instructions });
        }}
        isReadOnly={isReadOnly}
        isMultiline
        description="Who is writing, and how."
      />
      <ProfileField
        label="Audience"
        value={profile.audience}
        onChange={(audience) => {
          change({ audience });
        }}
        isReadOnly={isReadOnly}
      />
      <ProfileField
        label="Formality notes"
        value={profile.formality}
        onChange={(formality) => {
          change({ formality });
        }}
        isReadOnly={isReadOnly}
      />
      <div className="flex flex-wrap gap-x-4 gap-y-2">
        <OptionSelect
          label="Default tone"
          showsLabel
          options={tones}
          value={profile.defaultTone}
          onChange={(defaultTone) => {
            change({ defaultTone });
          }}
          isDisabled={isReadOnly}
        />
        <OptionSelect
          label="Default operation"
          showsLabel
          options={operations}
          value={profile.defaultOperation}
          onChange={(defaultOperation) => {
            change({ defaultOperation });
          }}
          isDisabled={isReadOnly}
        />
        <OptionSelect
          label="Languages"
          showsLabel
          options={directions}
          value={profile.sourceLanguage}
          onChange={(sourceLanguage) => {
            change({
              sourceLanguage,
              targetLanguage: otherLanguage(sourceLanguage),
            });
          }}
          isDisabled={isReadOnly}
        />
      </div>
      <PairsEditor
        title="Terms"
        description="Leave the translation empty to keep a term as it is."
        rowName="Term"
        columns={["Term", "Translation"]}
        pairs={profile.terms.map((term) => [term.text, term.translation])}
        onChange={(pairs) => {
          change({
            terms: pairs.map(([text, translation]) => ({ text, translation })),
          });
        }}
        isReadOnly={isReadOnly}
      />
      <PairsEditor
        title="Examples"
        description="What you would type, and how you would say it in the other language."
        rowName="Example"
        columns={["Original", "Your translation"]}
        pairs={profile.examples.map(({ source, result }) => [source, result])}
        onChange={(pairs) => {
          change({
            examples: pairs.map(([source, result]) => ({ source, result })),
          });
        }}
        isReadOnly={isReadOnly}
        max={maxExamples}
      />
      <CheckboxField
        isSelected={profile.localOnly}
        onChange={(localOnly) => {
          change({ localOnly });
        }}
        isDisabled={isReadOnly}
      >
        <CheckboxButton className="group flex items-center gap-2 text-sm outline-none data-[disabled]:opacity-50">
          <span
            aria-hidden="true"
            className="flex size-4 items-center justify-center rounded-sm border border-border text-xs text-on-accent group-data-[focus-visible]:ring-2 group-data-[focus-visible]:ring-accent group-data-[selected]:border-accent group-data-[selected]:bg-accent"
          >
            {profile.localOnly ? "✓" : ""}
          </span>
          Use only models on this Mac
        </CheckboxButton>
      </CheckboxField>
    </div>
  );
}
