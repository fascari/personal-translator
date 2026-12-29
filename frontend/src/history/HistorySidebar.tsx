import { useEffect, useRef } from "react";
import {
  Button,
  GridList,
  GridListHeader,
  GridListItem,
  GridListSection,
  Input,
  SearchField,
  Text,
} from "react-aria-components";
import { ConfirmDelete } from "../ConfirmDelete";
import { controlStyle } from "../OptionSelect";
import { secondaryButton } from "../translation/buttonStyles";
import { nameOf, operations } from "../translation/options";
import type { HistoryApi, HistoryEntry } from "./api";
import { groupByDay } from "./groupByDay";
import { useHistory } from "./useHistory";

interface Props {
  api: HistoryApi;
  /** Changes when a new result may have been saved. */
  revision: number;
  isSaving: boolean;
  onOpen: (entry: HistoryEntry) => void;
}

export function HistorySidebar({ api, revision, isSaving, onOpen }: Props) {
  const history = useHistory(api, revision);
  const { page, failure, search } = history;
  const searchBox = useRef<HTMLInputElement>(null);
  useEffect(() => {
    // The sidebar comes before the button that opened it, so Tab would skip it.
    searchBox.current?.focus();
  }, []);
  const isEmpty = page?.entries.length === 0;
  useEffect(() => {
    // The last entry left the screen and took the focus with it.
    if (isEmpty && document.activeElement === document.body) {
      searchBox.current?.focus();
    }
  }, [isEmpty]);

  return (
    <aside
      aria-label="History"
      className="flex w-70 shrink-0 flex-col gap-2 border-r border-border p-3"
    >
      <SearchField
        aria-label="Search history"
        value={search}
        onChange={history.setSearch}
        className="group flex items-center gap-1"
      >
        <Input
          ref={searchBox}
          placeholder="Search"
          autoCorrect="off"
          spellCheck={false}
          className="min-w-0 flex-1 rounded-md border border-border bg-surface-muted px-2 py-1 text-sm outline-none placeholder:text-content-muted data-[focus-visible]:ring-2 data-[focus-visible]:ring-accent [&::-webkit-search-cancel-button]:hidden"
        />
        <Button
          className={`${controlStyle} group-data-[empty]:hidden`}
        >
          <span aria-hidden="true">✕</span>
        </Button>
      </SearchField>
      {failure !== null && (
        <div className="flex flex-col items-start gap-2 text-sm">
          <p role="alert">{failure}</p>
          {!page && (
            <Button onPress={history.reload} className={secondaryButton}>
              Try again
            </Button>
          )}
        </div>
      )}
      {!isSaving && (
        <p className="text-xs text-content-muted">
          New results are not saved. You can turn this on in Settings.
        </p>
      )}
      <p role="status" className="text-sm text-content-muted empty:hidden">
        {isEmpty && (search.trim() === "" ? "No entries yet" : "Nothing found")}
      </p>
      {page && !isEmpty && (
        <>
          <GridList
            aria-label="Entries"
            className="flex min-h-0 flex-1 flex-col gap-3 overflow-y-auto outline-none"
          >
            {groupByDay(page.entries, new Date()).map(({ name, entries }) => (
              <GridListSection key={name} className="flex flex-col gap-0.5">
                <GridListHeader className="px-2 text-xs font-medium text-content-muted">
                  {name}
                </GridListHeader>
                {entries.map((entry) => (
                  <Entry
                    key={entry.id}
                    entry={entry}
                    onOpen={() => {
                      onOpen(entry);
                    }}
                    onDelete={() => void history.remove(entry.id)}
                  />
                ))}
              </GridListSection>
            ))}
          </GridList>
          <div className="flex flex-wrap gap-2">
            {page.hasMore && (
              <Button
                onPress={() => void history.showMore()}
                className={secondaryButton}
              >
                Show more
              </Button>
            )}
            <ConfirmDelete
              label="Clear all…"
              title="Delete the whole history?"
              description="This deletes every saved entry from this Mac. You can't undo this."
              onDelete={() => void history.clear()}
            />
          </div>
        </>
      )}
    </aside>
  );
}

interface EntryProps {
  entry: HistoryEntry;
  onOpen: () => void;
  onDelete: () => void;
}

function Entry({ entry, onOpen, onDelete }: EntryProps) {
  const { source, result, operation, provider, model } = entry;
  return (
    <GridListItem
      id={entry.id}
      textValue={source}
      onAction={onOpen}
      className="group flex cursor-default items-start gap-1 rounded-md px-2 py-1.5 outline-none data-[focus-visible]:ring-2 data-[focus-visible]:ring-accent data-[focus-visible]:ring-inset data-[hovered]:bg-surface-muted"
    >
      <div className="flex min-w-0 flex-1 flex-col">
        <span className="truncate text-sm">{source}</span>
        <span className="truncate text-sm text-content-muted">{result}</span>
        <Text
          slot="description"
          className="truncate text-xs text-content-muted"
        >
          {nameOf(operations, operation)}, {provider}, {model}
        </Text>
      </div>
      <Button
        aria-label="Delete"
        onPress={onDelete}
        className={`${controlStyle} opacity-0 group-data-[focus-visible-within]:opacity-100 group-data-[focused]:opacity-100 group-data-[hovered]:opacity-100`}
      >
        <span aria-hidden="true">✕</span>
      </Button>
    </GridListItem>
  );
}
