import { type Accessor, createMemo, createSignal, onCleanup } from "solid-js";

/** One line in the list of the omnibar. */
export interface Result {
  text: string;
  /** Positions of the matched characters. */
  at?: readonly number[];
  /** Results of several sources are ordered by this. Without one, a result goes to the end. */
  score?: number;
  icon?: "command" | "file" | "pull";
  isCode?: boolean;
  tag?: string;
  /** Goes to the right, such as the place of a symbol. */
  detail?: string;
  host?: string;
  keys?: string;
  run: (modified: boolean) => void;
}

/** Finds one kind of thing in the omnibar. */
export interface Source {
  /** The character that selects this source. Sources without one answer plain text together. */
  prefix: string;
  label: string;
  /** What Enter does together with the modifier key. */
  modified?: string;
  /** Runs once, when the user starts to use the source. */
  search: (query: Accessor<string>) => {
    results: Accessor<readonly Result[]>;
    busy?: Accessor<boolean>;
    empty: Accessor<string>;
  };
}

const [lists, setLists] = createSignal<readonly Source[][]>([], { ownedWrite: true });
const [omnibarText, setOmnibarText] = createSignal<string>();

export { omnibarText, setOmnibarText };

/** The sources of the opened page come before those of the application. */
export const sources = createMemo(() => lists().toReversed().flat());

/** Makes things findable while the calling component exists. */
export function registerSources(list: Source[]): void {
  setLists((all) => [...all, list]);
  onCleanup(() => setLists((all) => all.filter((l) => l !== list)));
}

/** Opens the omnibar with a prefix, or with "" for plain text. */
export const openOmnibar = (prefix: string): void => {
  setOmnibarText(prefix);
};

export const closeOmnibar = (): void => {
  setOmnibarText(undefined);
};
