import { useTranslation } from "react-i18next";
import { useEffect, useState } from "react";
import { Link, Outlet } from "@tanstack/react-router";
import {
  Activity,
  ArrowUpRight,
  Braces,
  Database,
  GitBranch,
  Menu,
  Radio,
  TerminalSquare,
} from "lucide-react";
import { SessionMenu } from "@/features/auth/session-menu";
import { StartupNotice } from "@/features/connection/status";
import { Button } from "@/components/ui/button";
import { Separator } from "@/components/ui/separator";
import {
  Sheet,
  SheetContent,
  SheetHeader,
  SheetTitle,
  SheetDescription,
  SheetTrigger,
} from "@/components/ui/sheet";
import { LanguageMenu } from "./language-menu";
import { ThemeMenu } from "./theme-menu";

const navClass =
  "flex items-center gap-3 rounded-lg px-3 py-2.5 text-sm text-muted-foreground transition-colors hover:bg-accent hover:text-accent-foreground focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring [&_svg]:size-4 [&[data-status=active]]:bg-primary/10 [&[data-status=active]]:text-primary";
function Navigation({ onNavigate }: { onNavigate?: () => void }) {
  const { t } = useTranslation();
  return (
    <>
      <Link
        to="/"
        onClick={onNavigate}
        className="flex items-center gap-3 px-2 py-1"
        aria-label="RaftScope"
      >
        <img
          src="/raftscope-logo.png"
          alt=""
          width={40}
          height={40}
          className="size-10 shrink-0 object-contain dark:invert"
        />
        <span className="text-lg font-semibold tracking-tight">
          RaftScope
          <small className="mt-0.5 block text-[10px] font-normal tracking-wider text-muted-foreground">
            {t("Distributed systems lab")}
          </small>
        </span>
      </Link>
      <div className="mt-8 mb-3 px-3 font-mono text-[10px] tracking-widest text-muted-foreground">
        {t("WORKSPACE / SHARED INSTANCE")}
      </div>
      <nav aria-label={t("Main navigation")} className="grid gap-1">
        <Link
          to="/"
          aria-label={t("Console")}
          className={navClass}
          activeOptions={{ exact: true }}
          onClick={onNavigate}
        >
          <Activity /> {t("Console")}
          <span className="ml-auto font-mono text-[10px] opacity-50">01</span>
        </Link>
        <Link to="/about" className={navClass} onClick={onNavigate}>
          <GitBranch /> {t("Architecture and boundaries")}{" "}
          <ArrowUpRight className="ml-auto opacity-50" />
        </Link>
      </nav>
      <div className="mt-7 mb-3 px-3 text-[10px] tracking-widest text-muted-foreground">
        {t("Observation panels")}
      </div>
      <nav aria-label={t("Panel navigation")} className="grid gap-1">
        {[
          { id: "scenarios", title: t("Guided experiments"), icon: GitBranch },
          { id: "cluster", title: t("Cluster topology"), icon: Radio },
          { id: "kv", title: t("KV operations"), icon: Braces },
          { id: "logs", title: t("Replicated log"), icon: Database },
          { id: "timeline", title: t("Event timeline"), icon: TerminalSquare },
        ].map(({ id, title, icon: Icon }) => (
          <Link
            key={id}
            to="/"
            hash={id}
            activeOptions={{ exact: true, includeHash: true }}
            className={navClass}
            onClick={onNavigate}
          >
            <Icon />
            {title}
          </Link>
        ))}
      </nav>
      <div className="mt-auto pt-8 px-3 text-xs text-muted-foreground">
        <Separator className="mb-5" />
        <span className="mr-2 inline-block size-1.5 rounded-full bg-primary" />{" "}
        {t("In-memory storage")}{" "}
        <small className="mt-3 block font-mono text-[9px] leading-6 tracking-wider">
          {t("5 NODES · 1 PROCESS")}
          <br />
          MIT 6.5840 / LEARNING DEMO
        </small>
      </div>
    </>
  );
}
export function Shell() {
  const { t } = useTranslation();
  const [open, setOpen] = useState(false);
  useEffect(() => {
    const media = matchMedia("(min-width: 768px)");
    const close = () => {
      if (media.matches) setOpen(false);
    };
    media.addEventListener("change", close);
    return () => media.removeEventListener("change", close);
  }, []);
  return (
    <div className="min-h-screen bg-background text-[13px] text-foreground">
      <aside className="fixed inset-y-0 left-0 hidden w-56 flex-col border-r bg-card p-4 py-6 md:flex">
        <Navigation />
      </aside>
      <div className="min-w-0 md:ml-56">
        <header className="flex min-h-18 flex-wrap items-center justify-between gap-3 border-b bg-card/70 px-4 py-4 lg:px-8">
          <div className="flex items-center gap-3">
            <Sheet open={open} onOpenChange={setOpen}>
              <SheetTrigger
                render={
                  <Button
                    variant="outline"
                    size="icon"
                    aria-label={t("Open navigation")}
                    className="md:hidden"
                  />
                }
              >
                <Menu />
              </SheetTrigger>
              <SheetContent
                side="left"
                className="overflow-y-auto p-4 data-[side=left]:w-72 max-w-[calc(100%-2rem)]"
              >
                <SheetHeader className="sr-only">
                  <SheetTitle>{t("Workspace navigation")}</SheetTitle>
                  <SheetDescription>{t("Pages and observation panels")}</SheetDescription>
                </SheetHeader>
                <Navigation onNavigate={() => setOpen(false)} />
              </SheetContent>
            </Sheet>
            <div className="text-xs text-muted-foreground">
              {t("Workspace")} <span className="mx-2 text-border">/</span>
              <span className="text-foreground">{t("Raft cluster")}</span>
            </div>
          </div>
          <div className="flex min-w-0 flex-wrap items-center gap-2">
            <LanguageMenu />
            <ThemeMenu />
            <SessionMenu />
          </div>
        </header>
        <StartupNotice />
        <main>
          <Outlet />
        </main>
        <footer className="mx-auto flex max-w-[1600px] flex-wrap justify-between gap-3 px-4 py-6 font-mono text-[10px] tracking-wider text-muted-foreground lg:px-8">
          <span>{t("Real consensus · shared observation · in-memory state")}</span>
          <span>6.5840 / RaftScope</span>
        </footer>
      </div>
    </div>
  );
}
