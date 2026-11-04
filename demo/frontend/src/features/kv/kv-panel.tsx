import { useTranslation } from "react-i18next";
import {
  Table,
  TableHeader,
  TableBody,
  TableRow,
  TableHead,
  TableCell,
} from "@/components/ui/table";
import { cn } from "@/lib/utils";
import { Textarea } from "@/components/ui/textarea";
import { NativeSelect, NativeSelectOption } from "@/components/ui/native-select";
import { ToggleGroup, ToggleGroupItem } from "@/components/ui/toggle-group";
import { Field, FieldLabel, FieldError } from "@/components/ui/field";
import { Input } from "@/components/ui/input";
import { Badge } from "@/components/ui/badge";
import { useEffect, useRef, useState } from "react";
import { useForm } from "@tanstack/react-form";
import { useMutation } from "@tanstack/react-query";
import { ArrowRight, Search } from "lucide-react";
import { Panel } from "@/components/console/panel";
import { Button } from "@/components/ui/button";
import { ApiFailure, errorMessage } from "@/api/http";
import { useAccess } from "@/features/auth/access";
import { useCluster } from "@/stores/cluster";
import { bytes, validateKey, validateValue, validateVersion } from "./validation";
import { executeKV, resultLabels, type KVInput } from "./operations";
import type { Operation } from "@/types/api";

export function KVPanel() {
  const { t } = useTranslation();
  const access = useAccess();
  const [mode, setMode] = useState<Operation>("put");
  const controller = useRef<AbortController | null>(null);
  const state = useCluster((s) => s.state);
  const mutation = useMutation({
    mutationFn: async (input: KVInput) => {
      if (!access.canOperate)
        throw new ApiFailure({
          code: "UNAUTHORIZED",
          message: "Cannot submit. Check your session and live connection.",
        });
      const id = useCluster.getState().clusterId;
      const current = new AbortController();
      controller.current = current;
      const timer = setTimeout(() => current.abort(), 5000);
      try {
        const result = await executeKV(input, current.signal);
        if (result.clusterId !== id || useCluster.getState().clusterId !== id)
          throw new DOMException("Cluster changed", "AbortError");
        return result;
      } finally {
        clearTimeout(timer);
      }
    },
    gcTime: 0,
  });
  const form = useForm({
    defaultValues: { key: "", value: "", version: "0" },
    onSubmit: async ({ value }) => {
      if (access.canOperate)
        await mutation.mutateAsync({ ...value, operation: mode }).catch(() => {});
    },
  });
  useEffect(() => () => controller.current?.abort(), []);
  useEffect(() => {
    void form.validate("change");
  }, [mode, form]);
  const error = mutation.error instanceof ApiFailure ? mutation.error : null;
  return (
    <Panel
      id="kv"
      title={t("KV workbench")}
      eyebrow={t("02 / KEY VALUE")}
      aside={
        <Badge variant="outline" className="gap-1.5 font-mono text-[10px]">
          {t("VERSIONED KV")}
        </Badge>
      }
    >
      <ToggleGroup
        aria-label={t("KV operation type")}
        value={[mode]}
        onValueChange={(values) => {
          if (values[0] === "put" || values[0] === "get") setMode(values[0]);
        }}
        disabled={mutation.isPending}
        className="w-full rounded-lg bg-muted p-1"
        spacing={1}
      >
        <ToggleGroupItem
          value="put"
          className="min-w-0 flex-1 text-xs data-pressed:bg-background data-pressed:shadow-sm"
        >
          {t("Put conditional write")}
        </ToggleGroupItem>
        <ToggleGroupItem
          value="get"
          className="min-w-0 flex-1 text-xs data-pressed:bg-background data-pressed:shadow-sm"
        >
          {t("Get consistent read")}
        </ToggleGroupItem>
      </ToggleGroup>
      <p className="my-4 text-xs leading-6 text-muted-foreground">
        {mode === "put"
          ? t("Use version 0 for a new key; updates must match the current version.")
          : t(
              "Consistent reads require majority commit and application, and count as one KV operation.",
            )}
      </p>
      <form
        onSubmit={(event) => {
          event.preventDefault();
          void form.handleSubmit();
        }}
        aria-label={t("Versioned KV form")}
      >
        <fieldset
          disabled={!access.canOperate || mutation.isPending}
          className="m-0 min-w-0 border-0 p-0"
        >
          <form.Field
            name="key"
            validators={{
              onChange: ({ value }) => validateKey(value),
              onSubmit: ({ value }) => validateKey(value),
            }}
          >
            {(field) => (
              <Field className="mb-4">
                <FieldLabel htmlFor="kv-key">
                  {t("Key")}{" "}
                  <span className="ml-auto font-mono text-[10px] font-normal text-muted-foreground">
                    {bytes(field.state.value)} / 256 bytes
                  </span>
                </FieldLabel>
                <Input
                  id="kv-key"
                  aria-label={t("Key")}
                  value={field.state.value}
                  onChange={(event) => field.handleChange(event.target.value)}
                  onBlur={field.handleBlur}
                  placeholder={t("e.g. hello")}
                  aria-invalid={field.state.meta.errors.length > 0}
                  aria-describedby="key-error"
                />
                <FieldError
                  id="key-error"
                  className="text-[11px] leading-5 text-destructive empty:hidden"
                >
                  {field.state.meta.errors.map((key) => t(key ?? "")).join("; ")}
                </FieldError>
              </Field>
            )}
          </form.Field>
          <form.Field
            name="value"
            validators={{
              onChange: ({ value }) => (mode === "put" ? validateValue(value) : undefined),
              onSubmit: ({ value }) => (mode === "put" ? validateValue(value) : undefined),
            }}
          >
            {(field) => (
              <Field className="mb-4">
                <FieldLabel htmlFor="kv-value">
                  {t("Value")}{" "}
                  <span className="ml-auto font-mono text-[10px] font-normal text-muted-foreground">
                    {bytes(field.state.value)} / 1024 bytes
                  </span>
                </FieldLabel>
                <Textarea
                  id="kv-value"
                  aria-label={t("Value")}
                  value={field.state.value}
                  onChange={(event) => field.handleChange(event.target.value)}
                  onBlur={field.handleBlur}
                  placeholder={t("Public demo data")}
                  rows={3}
                  disabled={!access.canOperate || mutation.isPending || mode === "get"}
                  aria-invalid={field.state.meta.errors.length > 0}
                  aria-describedby="value-error"
                />
                <FieldError
                  id="value-error"
                  className="text-[11px] leading-5 text-destructive empty:hidden"
                >
                  {field.state.meta.errors.map((key) => t(key ?? "")).join("; ")}
                </FieldError>
              </Field>
            )}
          </form.Field>
          <form.Field
            name="version"
            validators={{
              onChange: ({ value }) => (mode === "put" ? validateVersion(value) : undefined),
              onSubmit: ({ value }) => (mode === "put" ? validateVersion(value) : undefined),
            }}
          >
            {(field) => (
              <Field className="mb-4">
                <FieldLabel htmlFor="kv-version">{t("Expected version")}</FieldLabel>
                <Input
                  id="kv-version"
                  aria-label={t("Expected version")}
                  value={field.state.value}
                  onChange={(event) => field.handleChange(event.target.value)}
                  onBlur={field.handleBlur}
                  inputMode="numeric"
                  disabled={!access.canOperate || mutation.isPending || mode === "get"}
                  aria-invalid={field.state.meta.errors.length > 0}
                  aria-describedby="version-error"
                />
                <FieldError
                  id="version-error"
                  className="text-[11px] leading-5 text-destructive empty:hidden"
                >
                  {field.state.meta.errors.map((key) => t(key ?? "")).join("; ")}
                </FieldError>
              </Field>
            )}
          </form.Field>
          <form.Subscribe selector={(s) => s.canSubmit}>
            {(canSubmit) => (
              <Button
                type="submit"
                className="mt-4 w-full"
                disabled={!access.canOperate || mutation.isPending || !canSubmit}
              >
                {mutation.isPending
                  ? t("Waiting for commit and application…")
                  : mode === "put"
                    ? t("Submit Put")
                    : t("Submit Get")}
                <ArrowRight />
              </Button>
            )}
          </form.Subscribe>
        </fieldset>
      </form>
      <p className="mt-3 text-xs leading-6 text-muted-foreground">{access.reason}</p>
      {mutation.data && (
        <div
          className="mt-5 rounded-lg border border-emerald-600/30 bg-emerald-50 p-4 text-xs wrap-anywhere dark:bg-emerald-950/30 [&_pre]:my-3 [&_pre]:max-h-32 [&_pre]:overflow-auto [&_pre]:rounded-md [&_pre]:bg-background/70 [&_pre]:p-3 [&_pre]:whitespace-pre-wrap [&_small]:my-2 [&_small]:block [&_small]:font-mono [&_small]:text-[10px] [&_small]:text-muted-foreground"
          role="status"
        >
          <div className="flex flex-wrap items-center justify-between gap-2 text-primary [&_strong]:font-medium [&_span]:text-[11px] [&_span]:text-muted-foreground">
            <strong>
              {t("{{operation}} committed and applied", {
                operation: mutation.data.operation === "get" ? "Get" : "Put",
              })}
            </strong>
            <span>{mutation.data.durationMs} ms</span>
          </div>
          <div className="my-3 flex flex-wrap gap-2 text-[11px] text-muted-foreground">
            {t("Version")} <code>{mutation.data.version}</code>
            <span>{t("Key: {{key}}", { key: mutation.data.key })}</span>
          </div>
          <pre>{mutation.data.value || t("(empty value)")}</pre>
          <small>{t("Request {{id}}", { id: mutation.data.requestId })}</small>
          {mutation.data.operation === "get" && (
            <form.Subscribe selector={(s) => s.values.key}>
              {(key) => (
                <Button
                  variant="outline"
                  size="sm"
                  disabled={!access.canOperate || key !== mutation.data?.key}
                  onClick={() => {
                    if (mutation.data) form.setFieldValue("version", mutation.data.version);
                  }}
                >
                  {t("Use the read version in the form")}
                </Button>
              )}
            </form.Subscribe>
          )}
        </div>
      )}
      {mutation.error && (
        <div
          className={cn(
            "mt-5 rounded-lg border p-4 text-xs leading-6 wrap-anywhere [&_p]:my-2",
            error?.code === "WRITE_UNKNOWN"
              ? "border-amber-600/30 bg-amber-50 text-amber-900 dark:bg-amber-950/30 dark:text-amber-200"
              : "border-destructive/30 bg-destructive/5 text-destructive",
          )}
          role="alert"
        >
          <strong>{t(resultLabels[error?.code ?? ""] ?? "Request incomplete")}</strong>
          <p>{errorMessage(mutation.error, t)}</p>
          {error?.code === "WRITE_UNKNOWN" && (
            <>
              <p>{t("Verify key: {{key}}", { key: mutation.variables?.key })}</p>
              <Button
                variant="outline"
                disabled={!access.canOperate || mutation.isPending}
                onClick={() => {
                  if (mutation.variables)
                    mutation.mutate({ ...mutation.variables, operation: "get" });
                }}
              >
                <Search /> {t("Read again to verify")}
              </Button>
            </>
          )}
        </div>
      )}
      <RecentOperations />
      {state && <ReplicaView />}
    </Panel>
  );
}
function RecentOperations() {
  const { t } = useTranslation();
  const operations = useCluster((s) => s.state?.recentOperations);
  return (
    <section
      className="mt-6 border-t pt-5 [&_h3]:flex [&_h3]:flex-wrap [&_h3]:items-center [&_h3]:justify-between [&_h3]:gap-2 [&_h3>span]:text-[10px] [&_h3>span]:font-normal [&_h3>span]:text-muted-foreground [&_ol]:max-h-60 [&_ol]:overflow-auto [&_li]:border-b [&_li]:py-3 [&_li]:text-xs [&_li>div]:flex [&_li>div]:items-center [&_li>div]:gap-2 [&_code]:truncate [&_li>div>span:last-child]:ml-auto [&_li>div>span:last-child]:shrink-0 [&_li>div>span:last-child]:text-muted-foreground [&_li_p]:mt-2 [&_li_p]:wrap-anywhere"
      aria-label={t("Recent administrator operations")}
    >
      <h3>
        {t("Recent administrator operations")} <span>{t("Shared results / latest 20")}</span>
      </h3>
      {operations?.length ? (
        <ol>
          {operations.map((o) => (
            <li key={o.requestId}>
              <div>
                <span className="rounded bg-primary/10 px-1.5 py-1 font-mono text-[10px] text-primary">
                  {o.operation.toUpperCase()}
                </span>
                <code>{o.key}</code>
                <span>{o.durationMs} ms</span>
              </div>
              <p>
                {o.error ? (
                  <span
                    className={
                      o.error.code === "WRITE_UNKNOWN"
                        ? "text-amber-800 dark:text-amber-300"
                        : "text-xs leading-6 text-destructive"
                    }
                  >
                    {t(resultLabels[o.error.code] ?? o.error.code)} ·{" "}
                    {errorMessage(new ApiFailure(o.error), t)}
                  </span>
                ) : (
                  <>
                    {t("Success · version {{version}}", { version: o.result?.version })}{" "}
                    <span className="inline-block max-w-full truncate align-bottom text-muted-foreground">
                      {o.result?.value}
                    </span>
                  </>
                )}
              </p>
            </li>
          ))}
        </ol>
      ) : (
        <p className="py-5 text-xs leading-6 text-muted-foreground">
          {t("No completed administrator KV requests yet")}
        </p>
      )}
    </section>
  );
}
function ReplicaView() {
  const { t } = useTranslation();
  const nodes = useCluster((s) => s.state?.nodes);
  const [selected, setSelected] = useState(0);
  const node = nodes?.[selected];
  return (
    <details className="mt-5 border-t pt-4 [&_summary]:mb-4 [&_summary]:cursor-pointer [&_summary]:text-xs [&_summary]:text-muted-foreground">
      <summary>{t("Debug replica · may lag")}</summary>
      <Field className="mb-4">
        <FieldLabel htmlFor="replica-node">{t("Debug node")}</FieldLabel>
        <NativeSelect
          id="replica-node"
          className="w-full"
          value={selected}
          onChange={(event) => setSelected(Number(event.target.value))}
        >
          {nodes?.map((n) => (
            <NativeSelectOption key={n.id} value={n.id}>
              {t(n.running ? "Node {{id}}" : "Node {{id}} (stopped)", { id: n.id })}
            </NativeSelectOption>
          ))}
        </NativeSelect>
      </Field>
      <p className="mt-3 text-xs leading-6 text-muted-foreground">
        {t("Local replicas are for observation and cannot replace a consistent Get.")}
      </p>
      {node && Object.keys(node.kv).length ? (
        <div className="max-h-48 overflow-auto rounded-lg border">
          <Table
            containerClassName="overflow-visible"
            className="table-fixed text-xs [&_td]:align-top [&_td]:whitespace-normal [&_td]:wrap-anywhere"
          >
            <TableHeader>
              <TableRow>
                <TableHead>{t("Key")}</TableHead>
                <TableHead>{t("Value")}</TableHead>
                <TableHead>{t("Version")}</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {Object.entries(node.kv).map(([key, value]) => (
                <TableRow key={key}>
                  <TableCell>{key}</TableCell>
                  <TableCell>{value.value}</TableCell>
                  <TableCell>{value.version}</TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
        </div>
      ) : (
        <p className="py-5 text-xs leading-6 text-muted-foreground">
          {t("This node has no KV data")}
        </p>
      )}
    </details>
  );
}
