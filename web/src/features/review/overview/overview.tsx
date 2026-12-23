import { createMemo, createSignal, For, Show } from "solid-js";
import type { Check, PullRequest, Reviewer, Thread } from "~/api";
import {
  Age,
  Avatar,
  CodeName,
  Fact,
  FactFold,
  Label,
  Markdown,
  type Status,
  StatusIcon,
  toast,
  toastError,
} from "~/ui";
import type { Navigator } from "../navigator";
import type { ReviewStore } from "../store";
import { openLink } from "../thread/comment";
import { fileLinks } from "../thread/file-links";
import { describeChecks, groupChecks, statusOfCheck } from "./checks";
import { Merging } from "./merging";
import s from "./overview.module.css";
import type { OverviewState } from "./state";
import { TimelineView } from "./timeline-view";

interface Props {
  store: ReviewStore;
  nav: Navigator;
  state: OverviewState;
  onThread: (t: Thread) => void;
}

/** The page about the pull request itself: what it is for, what happened, and what is missing. */
export function Overview(props: Props) {
  return (
    <Show when={props.store.pull()}>
      {(pr) => (
        <div class={s.overview} tabIndex={-1} ref={props.state.setScroller}>
          <div class={s.columns}>
            <div class={s.story}>
              <header class={s.about}>
                <Heading pull={pr()} />
                <Show when={pr().bodyHtml} fallback={<p class="soft">No description.</p>}>
                  <Markdown
                    html={pr().bodyHtml}
                    onLink={openLink}
                    findFile={fileLinks(props.store, props.nav)}
                  />
                </Show>
              </header>
              <div class={s.timeline}>
                <TimelineView {...props} />
              </div>
            </div>
            <aside class={s.facts}>
              <Reviewers pull={pr()} />
              <Checks pull={pr()} />
              <Merging store={props.store} />
            </aside>
          </div>
        </div>
      )}
    </Show>
  );
}

function Branch(props: { name: string }) {
  return (
    <CodeName
      text={props.name}
      hint="Copy the name"
      onClick={() => navigator.clipboard.writeText(props.name).then(() => toast("Copied."), toastError)}
    />
  );
}

function Heading(props: { pull: PullRequest }) {
  return (
    <>
      <h1 class={s.title}>{props.pull.title}</h1>
      <div class={s.byline}>
        <span class="row">
          <Avatar actor={props.pull.author} size={16} />
          <strong>{props.pull.author.login}</strong>
          <span class="soft">
            opened <Age at={props.pull.createdAt} /> ago, updated <Age at={props.pull.updatedAt} /> ago
          </span>
        </span>
        <span class="row">
          <Branch name={props.pull.headRef} />
          <span class="soft">into</span>
          <Branch name={props.pull.baseRef} />
        </span>
      </div>
      <Show when={props.pull.labels.length > 0}>
        <div class={s.labels}>
          <For each={props.pull.labels}>{(l) => <Label name={l.name} color={l.color} />}</For>
        </div>
      </Show>
    </>
  );
}

const VERDICT: Record<string, [Status, string]> = {
  CHANGES_REQUESTED: ["asks", "Requested changes"],
  APPROVED: ["ok", "Approved"],
  REQUESTED: ["wait", "Not reviewed yet"],
  COMMENTED: ["said", "Commented"],
  DISMISSED: ["none", "Review dismissed"],
};
const VERDICTS = Object.keys(VERDICT);

function Reviewers(props: { pull: PullRequest }) {
  const sorted = createMemo(() =>
    [...props.pull.reviewers].sort((a, b) => VERDICTS.indexOf(a.state) - VERDICTS.indexOf(b.state)),
  );
  const title = () => {
    const rules = props.pull.rules;
    if (rules && rules.approvals > 0) {
      return `${rules.approved} of ${rules.approvals} approvals`;
    }
    const given = props.pull.reviewers.filter((r) => r.state === "APPROVED").length;
    return given === 0 ? "No approvals yet" : `${given} approval${given === 1 ? "" : "s"}`;
  };
  return (
    <section class={s.section}>
      <h2>{title()}</h2>
      <For each={sorted()}>{(r) => <ReviewerRow reviewer={r} head={props.pull.headSha} />}</For>
    </section>
  );
}

function ReviewerRow(props: { reviewer: Reviewer; head: string }) {
  const status = () => (VERDICT[props.reviewer.state] ?? VERDICT.COMMENTED)[0];
  const verdict = () => {
    const [, text] = VERDICT[props.reviewer.state] ?? VERDICT.COMMENTED;
    const old = props.reviewer.state === "APPROVED" && props.reviewer.sha !== props.head;
    return old ? "Approved an older version" : text;
  };
  const role = () =>
    [props.reviewer.codeOwner && "code owner", props.reviewer.team && "team"].filter(Boolean).join(", ");
  return (
    <div class={s.reviewer}>
      <Avatar actor={props.reviewer} size={20} />
      <strong class="clip">{props.reviewer.login}</strong>
      <small class="nowrap">{role()}</small>
      <span class="spacer" />
      <Show when={props.reviewer.at}>{(at) => <Age at={at()} />}</Show>
      <span class={`${s.verdict} ${s[status()] ?? ""}`}>{verdict()}</span>
      <StatusIcon status={status()} label={verdict()} />
    </div>
  );
}

function Checks(props: { pull: PullRequest }) {
  const [shown, setShown] = createSignal<"passed" | "skipped">();
  const groups = createMemo(() => groupChecks(props.pull.checks));
  const row = (c: Check) => (
    <Fact
      status={statusOfCheck(c)}
      title={
        <Show when={c.url} fallback={c.name}>
          <a href={c.url} target="_blank" rel="noopener" title={`Open the log of ${c.name}`}>
            {c.name}
          </a>
        </Show>
      }
      detail={c.description}
      end={
        <Show when={props.pull.rules?.checks.includes(c.name)}>
          <small>required</small>
        </Show>
      }
    />
  );
  const fold = (kind: "passed" | "skipped", status: Status) => (
    <Show when={groups()[kind].length > 0}>
      <FactFold
        status={status}
        title={`${groups()[kind].length} ${kind}`}
        detail={groups()
          [kind].map((c) => c.name)
          .join(", ")}
        open={shown() === kind}
        onToggle={() => setShown(shown() === kind ? undefined : kind)}
      />
      <Show when={shown() === kind}>
        <For each={groups()[kind]}>{row}</For>
      </Show>
    </Show>
  );
  return (
    <section class={s.section}>
      <h2>{describeChecks(groups())}</h2>
      <For each={[...groups().failed, ...groups().running]}>{row}</For>
      {fold("passed", "ok")}
      {fold("skipped", "none")}
    </section>
  );
}
