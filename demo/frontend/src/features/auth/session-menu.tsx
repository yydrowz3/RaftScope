import { Field, FieldLabel } from "@/components/ui/field";
import { Input } from "@/components/ui/input";
import { useState } from "react";
import {
  Dialog,
  DialogTrigger,
  DialogContent,
  DialogClose,
  DialogTitle,
  DialogDescription,
} from "@/components/ui/dialog";
import { useForm } from "@tanstack/react-form";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { LockKeyhole, LogOut, X } from "lucide-react";
import { Button } from "@/components/ui/button";
import { errorMessage, request } from "@/api/http";
import { sessionKey, useSession } from "./session";
import type { SessionResponse } from "@/types/api";

export function SessionMenu() {
  const session = useSession();
  const client = useQueryClient();
  const [open, setOpen] = useState(false);
  const form = useForm({
    defaultValues: { password: "" },
    onSubmit: async () => {
      await login.mutateAsync().catch(() => {});
    },
  });
  const login = useMutation({
    // Password stays in the local form/active fetch, never in mutation variables or cache.
    mutationFn: () => {
      const password = form.getFieldValue("password");
      form.reset();
      return request<SessionResponse>("/auth/login", {
        method: "POST",
        body: JSON.stringify({ password }),
      });
    },
    onSuccess: (data) => {
      client.setQueryData(sessionKey, data);
      setOpen(false);
    },
    gcTime: 0,
  });
  const logout = useMutation({
    mutationFn: () => request<SessionResponse>("/auth/logout", { method: "POST" }),
    onSuccess: (data) => {
      client.setQueryData(sessionKey, data);
      void client.invalidateQueries({ queryKey: sessionKey });
    },
  });
  function changeOpen(next: boolean) {
    if (login.isPending) return;
    form.reset();
    login.reset();
    setOpen(next);
  }
  return (
    <div className="flex min-w-0 flex-wrap items-center justify-end gap-2">
      <span className="text-xs text-muted-foreground">
        {session.data?.authenticated ? "管理员" : "只读访客"}
      </span>
      {session.data?.authenticated ? (
        <Button variant="outline" onClick={() => logout.mutate()} disabled={logout.isPending}>
          <LogOut />
          {logout.isPending ? "正在注销…" : "注销"}
        </Button>
      ) : (
        <Dialog open={open} onOpenChange={changeOpen}>
          <DialogTrigger
            render={<Button variant="outline" disabled={!session.data?.adminConfigured} />}
          >
            <LockKeyhole />
            管理员登录
          </DialogTrigger>
          <DialogContent
            showCloseButton={false}
            className="max-h-[calc(100dvh-2rem)] overflow-y-auto"
          >
            <div className="flex items-center justify-between gap-4">
              <DialogTitle>管理员登录</DialogTitle>
              <DialogClose
                render={
                  <Button
                    variant="ghost"
                    size="icon"
                    aria-label="关闭登录"
                    disabled={login.isPending}
                  />
                }
              >
                <X />
              </DialogClose>
            </div>
            <DialogDescription>
              登录后可操作这个共享集群。请勿输入任何私密业务数据。
            </DialogDescription>
            <form
              onSubmit={(event) => {
                event.preventDefault();
                void form.handleSubmit();
              }}
            >
              <form.Field
                name="password"
                validators={{
                  onChange: ({ value }) => (!value ? "请输入管理员密码" : undefined),
                }}
              >
                {(field) => (
                  <Field className="mb-4">
                    <FieldLabel htmlFor="admin-password">管理员密码</FieldLabel>
                    <Input
                      id="admin-password"
                      autoFocus
                      type="password"
                      autoComplete="current-password"
                      value={field.state.value}
                      onChange={(event) => field.handleChange(event.target.value)}
                      onBlur={field.handleBlur}
                      required
                      disabled={login.isPending}
                    />
                  </Field>
                )}
              </form.Field>
              {login.error && (
                <p role="alert" className="text-xs leading-6 text-destructive">
                  {errorMessage(login.error)}
                </p>
              )}
              <Button type="submit" className="mt-4 w-full" disabled={login.isPending}>
                {login.isPending ? "正在验证…" : "登录"}
              </Button>
            </form>
          </DialogContent>
        </Dialog>
      )}
      {session.isError && (
        <span role="alert" className="text-xs leading-6 text-destructive">
          会话查询失败 <button onClick={() => void session.refetch()}>重试</button>
        </span>
      )}
      {session.data && !session.data.adminConfigured && (
        <span className="text-muted-foreground">管理员未配置</span>
      )}
      {logout.error && (
        <span role="alert" className="text-xs leading-6 text-destructive">
          {errorMessage(logout.error)}
        </span>
      )}
    </div>
  );
}
