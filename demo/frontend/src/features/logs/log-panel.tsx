import { useTranslation } from "react-i18next";
import {
  Table,
  TableHeader,
  TableBody,
  TableRow,
  TableHead,
  TableCell,
} from "@/components/ui/table";
import { useEffect } from "react";
import { Panel } from "@/components/console/panel";
import { useCluster } from "@/stores/cluster";
import type { NodeState } from "@/types/api";
function status(index: number, node: NodeState) {
  return index <= node.lastApplied
    ? "Applied"
    : index <= node.commitIndex
      ? "Committed"
      : "Uncommitted";
}
function statusClass(index: number, node: NodeState) {
  return index <= node.lastApplied
    ? "border-emerald-300 bg-emerald-50 text-emerald-800 dark:border-emerald-800 dark:bg-emerald-950/40 dark:text-emerald-300"
    : index <= node.commitIndex
      ? "border-blue-300 bg-blue-50 text-blue-800 dark:border-blue-800 dark:bg-blue-950/40 dark:text-blue-300"
      : "border-amber-300 bg-amber-50 text-amber-800 dark:border-amber-800 dark:bg-amber-950/40 dark:text-amber-300";
}
export function LogPanel() {
  const { t } = useTranslation();
  const nodes = useCluster((s) => s.state?.nodes);
  const selected = useCluster((s) => s.selectedLog);
  const select = useCluster((s) => s.selectLog);
  const displayed = nodes?.map((n) => ({ ...n, logs: n.logs.slice(-100) }));
  const indices = [
    ...new Set(
      displayed?.flatMap((n) => [
        ...n.logs.map((l) => l.index),
        ...(n.snapshotIndex > 0 ? [n.snapshotIndex] : []),
      ]) ?? [],
    ),
  ].sort((a, b) => a - b);
  const selectedNode = displayed?.find((n) => n.id === selected?.nodeId);
  const selectedEntry = selectedNode?.logs.find((l) => l.index === selected?.index);
  useEffect(() => {
    if (selected && !selectedEntry) select(null);
  }, [selected, selectedEntry, select]);
  const truncated = displayed?.some(
    (n) => n.logs.length >= 100 || (n.logs[0]?.index ?? n.firstLogIndex) > n.firstLogIndex,
  );
  return (
    <Panel
      id="logs"
      title={t("Replicated log")}
      eyebrow={t("03 / REPLICATED LOG")}
      className="col-span-full"
      aside={
        <div className="flex flex-wrap gap-3 text-[10px] [&>span]:before:mr-1.5 [&>span]:before:inline-block [&>span]:before:size-1.5 [&>span]:before:rounded-sm [&>span]:before:bg-current">
          <span className="text-emerald-800 dark:text-emerald-300">{t("Applied")}</span>
          <span className="text-blue-800 dark:text-blue-300">{t("Committed")}</span>
          <span className="text-amber-800 dark:text-amber-300">{t("Uncommitted")}</span>
        </div>
      }
    >
      {displayed && indices.length ? (
        <div
          className="max-h-[390px] overflow-auto rounded-lg border focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
          role="region"
          aria-label={t("Log table scroll area")}
          tabIndex={0}
        >
          <Table
            containerClassName="overflow-visible"
            className="min-w-[600px] table-fixed border-separate border-spacing-0 text-[11px] [&_th]:border-r [&_th]:border-b [&_th]:p-2 [&_th]:align-top [&_th]:whitespace-normal [&_td]:border-r [&_td]:border-b [&_td]:align-top [&_td]:whitespace-normal [&_thead_th]:sticky [&_thead_th]:top-0 [&_thead_th]:z-10 [&_thead_th]:bg-muted [&_thead_th]:text-xs [&_thead_th>span]:block [&_thead_th>span]:text-[10px] [&_thead_th>span]:font-normal [&_thead_th>span]:text-muted-foreground [&_thead_th>small]:block [&_thead_th>small]:text-[10px] [&_thead_th>small]:font-normal [&_thead_th>small]:text-muted-foreground [&_th:first-child]:w-20 [&_th:first-child]:font-mono [&_th:first-child]:text-[10px] [&_th:last-child]:border-r-0 [&_td:last-child]:border-r-0"
          >
            <caption className="sr-only">{t("Node logs aligned by global index")}</caption>
            <TableHeader>
              <TableRow>
                <TableHead scope="col">{t("Global index")}</TableHead>
                {displayed.map((n) => (
                  <TableHead scope="col" key={n.id}>
                    {t("Node {{id}}", { id: n.id })}
                    <span>
                      {n.running ? t("Running") : t("Stopped")} · commit {n.commitIndex} / applied{" "}
                      {n.lastApplied}
                    </span>
                    <small>
                      {t("Snapshot ≤")} {n.snapshotIndex} / term {n.snapshotTerm}
                    </small>
                  </TableHead>
                ))}
              </TableRow>
            </TableHeader>
            <TableBody>
              {indices.map((index) => (
                <TableRow key={index}>
                  <TableHead scope="row">#{index}</TableHead>
                  {displayed.map((n) => {
                    const log = n.logs.find((l) => l.index === index);
                    return (
                      <TableCell key={n.id}>
                        {log ? (
                          <button
                            className={`grid w-full cursor-pointer gap-1.5 rounded-md border p-2.5 text-left aria-pressed:outline-2 aria-pressed:outline-offset-1 aria-pressed:outline-ring [&>span]:flex [&>span]:justify-between [&>span]:gap-1.5 [&>span]:font-mono [&>span]:text-[10px] [&_b]:font-normal [&>strong]:text-xs [&>strong]:font-medium [&>small]:font-mono [&>small]:text-[10px] [&>small]:wrap-anywhere [&>small]:text-muted-foreground ${statusClass(index, n)}`}
                            aria-pressed={selected?.nodeId === n.id && selected.index === index}
                            aria-label={t("Node {{id}} log {{index}}: {{status}}", {
                              id: n.id,
                              index,
                              status: t(status(index, n)),
                            })}
                            onClick={() => select({ nodeId: n.id, index })}
                          >
                            <span>
                              term {log.term}
                              <b>{t(status(index, n))}</b>
                            </span>
                            <strong>
                              {log.internal ? t("Internal no-op") : t("User operation")}
                            </strong>
                            <small>{log.summary}</small>
                          </button>
                        ) : index <= n.snapshotIndex ? (
                          <span className="block rounded border border-dashed border-violet-300 bg-violet-50 p-2.5 text-[10px] text-violet-800 dark:border-violet-800 dark:bg-violet-950/30 dark:text-violet-300 [&_small]:mt-1.5 [&_small]:block [&_small]:text-muted-foreground">
                            <span>
                              {index === n.snapshotIndex
                                ? t("Snapshot boundary {{index}}", { index: n.snapshotIndex })
                                : t("Covered by snapshot")}
                            </span>
                            <small>{t("Log contents no longer retained")}</small>
                          </span>
                        ) : index <= n.lastLogIndex &&
                          index < (n.logs[0]?.index ?? n.firstLogIndex) ? (
                          <span className="block p-3 text-[10px] text-muted-foreground">
                            {t("Display truncated")}
                          </span>
                        ) : (
                          <span
                            className="block p-3 text-[10px] text-muted-foreground"
                            aria-label={t("Node {{id}} has no log {{index}}", { id: n.id, index })}
                          >
                            —
                          </span>
                        )}
                      </TableCell>
                    );
                  })}
                </TableRow>
              ))}
            </TableBody>
          </Table>
        </div>
      ) : (
        <div className="mb-4 flex min-h-44 items-center justify-center rounded-lg border border-dashed bg-muted/30 p-6 text-center text-xs text-muted-foreground">
          {nodes ? t("No retained logs or snapshot boundary") : t("Waiting for node logs")}
        </div>
      )}
      {truncated && (
        <p className="mt-3 text-xs leading-6 text-amber-800 dark:text-amber-300">
          {t(
            "Only the latest 100 logs per node are shown. Earlier display is truncated; compaction follows the snapshot boundary.",
          )}
        </p>
      )}
      {selected && selectedEntry && selectedNode && (
        <div
          className="mt-4 flex flex-wrap items-center gap-3 rounded-lg border bg-primary/5 p-3 text-xs [&>p]:basis-full [&>p]:wrap-anywhere [&>span]:text-muted-foreground"
          role="region"
          aria-label={t("Selected log")}
        >
          <strong>
            {t("Node")} {selected.nodeId} {t("/ global index")} {selected.index}
          </strong>
          <span>
            term {selectedEntry.term} · {status(selected.index, selectedNode)}
          </span>
          <p>
            {selectedEntry.internal
              ? t("Internal no-op; advances the applied index only")
              : t("User request log")}{" "}
            · {selectedEntry.summary}
          </p>
          <button
            className="text-primary underline underline-offset-4 hover:text-primary/80 focus-visible:outline-2 focus-visible:outline-offset-4 focus-visible:outline-ring"
            onClick={() => select(null)}
          >
            {t("Clear log selection")}
          </button>
        </div>
      )}
      <p className="mt-3 text-xs leading-6 text-muted-foreground">
        {t(
          "Rows align by global index. Commit and application status use actual node indexes; snapshot markers do not imply log contents are retained.",
        )}
      </p>
    </Panel>
  );
}
