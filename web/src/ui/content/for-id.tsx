import { type Accessor, createMemo, For, type JSX } from "solid-js";

/**
 * Like For, but an item keeps its elements for as long as its id is in the list.
 * Data that was loaded again then does not close a comment box inside of an item.
 */
export function ForId<T extends { id: string }>(props: {
  each: readonly T[];
  children: (item: Accessor<T>) => JSX.Element;
}) {
  const byId = createMemo(() => new Map(props.each.map((x) => [x.id, x])));
  return (
    <For each={[...byId().keys()]}>
      {(id) => {
        let last = byId().get(id)!;
        return props.children(() => {
          last = byId().get(id) ?? last;
          return last;
        });
      }}
    </For>
  );
}
