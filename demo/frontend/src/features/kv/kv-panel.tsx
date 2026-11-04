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
  const access = useAccess();
  const [mode, setMode] = useState<Operation>("put");
  const controller = useRef<AbortController | null>(null);
  const state = useCluster((s) => s.state);
  const mutation = useMutation({
    mutationFn: async (input: KVInput) => {
      if (!access.canOperate)
        throw new ApiFailure({
          code: "UNAUTHORIZED",
          message: "当前不可提交，请检查身份与实时连接",
        });
      const id = useCluster.getState().clusterId;
      const current = new AbortController();
      controller.current = current;
      const timer = setTimeout(() => current.abort(), 5000);
      try {
        const result = await executeKV(input, current.signal);
        if (result.clusterId !== id || useCluster.getState().clusterId !== id)
          throw new DOMException("集群已更换", "AbortError");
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
      title="KV 操作台"
      eyebrow="02 / KEY VALUE"
      aside={<span className="badge">VERSIONED KV</span>}
    >
      <div className="mode-tabs" role="group" aria-label="KV 操作类型">
        <Button
          variant={mode === "put" ? "secondary" : "ghost"}
          aria-pressed={mode === "put"}
          disabled={mutation.isPending}
          onClick={() => setMode("put")}
        >
          Put 条件写入
        </Button>
        <Button
          variant={mode === "get" ? "secondary" : "ghost"}
          aria-pressed={mode === "get"}
          disabled={mutation.isPending}
          onClick={() => setMode("get")}
        >
          Get 一致性读取
        </Button>
      </div>
      <p className="kv-intro">
        {mode === "put"
          ? "新键使用版本 0；更新需要匹配当前版本。"
          : "正式读取经过多数派提交与应用，会占用一次 KV 操作额度。"}
      </p>
      <form
        onSubmit={(event) => {
          event.preventDefault();
          void form.handleSubmit();
        }}
        aria-label="版本 KV 表单"
      >
        <fieldset disabled={!access.canOperate || mutation.isPending} className="kv-fieldset">
          <form.Field
            name="key"
            validators={{
              onChange: ({ value }) => validateKey(value),
              onSubmit: ({ value }) => validateKey(value),
            }}
          >
            {(field) => (
              <label className="field">
                键<span className="input-meta">{bytes(field.state.value)} / 256 bytes</span>
                <input
                  aria-label="键"
                  value={field.state.value}
                  onChange={(event) => field.handleChange(event.target.value)}
                  onBlur={field.handleBlur}
                  placeholder="例如 hello"
                  aria-invalid={field.state.meta.errors.length > 0}
                  aria-describedby="key-error"
                />
                <span id="key-error" className="field-error">
                  {field.state.meta.errors.join("；")}
                </span>
              </label>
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
              <label className="field">
                值<span className="input-meta">{bytes(field.state.value)} / 1024 bytes</span>
                <textarea
                  aria-label="值"
                  value={field.state.value}
                  onChange={(event) => field.handleChange(event.target.value)}
                  onBlur={field.handleBlur}
                  placeholder="公开演示数据"
                  rows={3}
                  disabled={!access.canOperate || mutation.isPending || mode === "get"}
                  aria-invalid={field.state.meta.errors.length > 0}
                  aria-describedby="value-error"
                />
                <span id="value-error" className="field-error">
                  {field.state.meta.errors.join("；")}
                </span>
              </label>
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
              <label className="field">
                预期版本
                <input
                  aria-label="预期版本"
                  value={field.state.value}
                  onChange={(event) => field.handleChange(event.target.value)}
                  onBlur={field.handleBlur}
                  inputMode="numeric"
                  disabled={!access.canOperate || mutation.isPending || mode === "get"}
                  aria-invalid={field.state.meta.errors.length > 0}
                  aria-describedby="version-error"
                />
                <span id="version-error" className="field-error">
                  {field.state.meta.errors.join("；")}
                </span>
              </label>
            )}
          </form.Field>
          <form.Subscribe selector={(s) => s.canSubmit}>
            {(canSubmit) => (
              <Button
                type="submit"
                className="primary-action"
                disabled={!access.canOperate || mutation.isPending || !canSubmit}
              >
                {mutation.isPending
                  ? "正在等待提交与应用…"
                  : mode === "put"
                    ? "提交 Put"
                    : "提交 Get"}
                <ArrowRight />
              </Button>
            )}
          </form.Subscribe>
        </fieldset>
      </form>
      <p className="permission-note">{access.reason}</p>
      {mutation.data && (
        <div className="kv-result" role="status">
          <div className="result-heading">
            <strong>{mutation.data.operation === "get" ? "Get" : "Put"} 已提交并应用</strong>
            <span>{mutation.data.durationMs} ms</span>
          </div>
          <div className="result-version">
            版本 <code>{mutation.data.version}</code>
            <span>键：{mutation.data.key}</span>
          </div>
          <pre>{mutation.data.value || "（空值）"}</pre>
          <small>请求 {mutation.data.requestId}</small>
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
                  将读取版本填入表单
                </Button>
              )}
            </form.Subscribe>
          )}
        </div>
      )}
      {mutation.error && (
        <div
          className={`kv-result error-result ${error?.code === "WRITE_UNKNOWN" ? "unknown-result" : ""}`}
          role="alert"
        >
          <strong>{resultLabels[error?.code ?? ""] ?? "请求未完成"}</strong>
          <p>{errorMessage(mutation.error)}</p>
          {error?.code === "WRITE_UNKNOWN" && (
            <>
              <p>核对键：{mutation.variables?.key}</p>
              <Button
                variant="outline"
                disabled={!access.canOperate || mutation.isPending}
                onClick={() => {
                  if (mutation.variables)
                    mutation.mutate({ ...mutation.variables, operation: "get" });
                }}
              >
                <Search />
                重新读取核对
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
  const operations = useCluster((s) => s.state?.recentOperations);
  return (
    <section className="recent-operations" aria-label="最近管理员操作">
      <h3>
        最近管理员操作 <span>共享结果 / 最近 20 条</span>
      </h3>
      {operations?.length ? (
        <ol>
          {operations.map((o) => (
            <li key={o.requestId}>
              <div>
                <span className="operation-verb">{o.operation.toUpperCase()}</span>
                <code>{o.key}</code>
                <span>{o.durationMs} ms</span>
              </div>
              <p>
                {o.error ? (
                  <span
                    className={
                      o.error.code === "WRITE_UNKNOWN" ? "uncertain-label" : "error-message"
                    }
                  >
                    {resultLabels[o.error.code] ?? o.error.code} · {o.error.message}
                  </span>
                ) : (
                  <>
                    成功 · 版本 {o.result?.version}{" "}
                    <span className="operation-value">{o.result?.value}</span>
                  </>
                )}
              </p>
            </li>
          ))}
        </ol>
      ) : (
        <p className="empty-copy">尚无已完成的管理员 KV 请求</p>
      )}
    </section>
  );
}
function ReplicaView() {
  const nodes = useCluster((s) => s.state?.nodes);
  const [selected, setSelected] = useState(0);
  const node = nodes?.[selected];
  return (
    <details className="replica-debug">
      <summary>调试副本 · 可能滞后</summary>
      <label className="field">
        调试节点
        <select value={selected} onChange={(event) => setSelected(Number(event.target.value))}>
          {nodes?.map((n) => (
            <option key={n.id} value={n.id}>
              节点 {n.id}
              {n.running ? "" : "（已停止）"}
            </option>
          ))}
        </select>
      </label>
      <p className="permission-note">本地副本仅供观察，不能替代正式一致性 Get。</p>
      {node && Object.keys(node.kv).length ? (
        <div className="replica-table">
          <table>
            <thead>
              <tr>
                <th>键</th>
                <th>值</th>
                <th>版本</th>
              </tr>
            </thead>
            <tbody>
              {Object.entries(node.kv).map(([key, value]) => (
                <tr key={key}>
                  <td>{key}</td>
                  <td>{value.value}</td>
                  <td>{value.version}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      ) : (
        <p className="empty-copy">此节点没有键值数据</p>
      )}
    </details>
  );
}
