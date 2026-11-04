import { Link, Outlet } from "@tanstack/react-router";
import {
  Activity,
  ArrowUpRight,
  Braces,
  Database,
  GitBranch,
  Layers3,
  Radio,
  TerminalSquare,
} from "lucide-react";
import { SessionMenu } from "@/features/auth/session-menu";

export function Shell() {
  return (
    <div className="console-shell dark">
      <aside className="sidebar">
        <Link to="/" className="brand" aria-label="Raft Lab 控制台">
          <span className="brand-symbol">
            <Layers3 />
          </span>
          <span>
            RAFT<span className="brand-light"> / LAB</span>
            <small>分布式系统实验台</small>
          </span>
        </Link>
        <div className="sidebar-label">WORKSPACE / 共享实例</div>
        <nav aria-label="主导航">
          <Link
            to="/"
            aria-label="控制台"
            className="nav-link"
            activeProps={{ className: "nav-link active" }}
            activeOptions={{ exact: true }}
          >
            <Activity />
            控制台<span className="nav-index">01</span>
          </Link>
          <Link to="/about" className="nav-link" activeProps={{ className: "nav-link active" }}>
            <GitBranch />
            架构与边界
            <ArrowUpRight className="nav-index" />
          </Link>
        </nav>
        <div className="sidebar-label">观察面板</div>
        <nav aria-label="面板导航">
          <a href="/#scenarios" className="nav-link">
            <GitBranch />
            预设演示
          </a>
          <a href="/#cluster" className="nav-link">
            <Radio />
            集群拓扑
          </a>
          <a href="/#kv" className="nav-link">
            <Braces />
            KV 操作
          </a>
          <a href="/#logs" className="nav-link">
            <Database />
            复制日志
          </a>
          <a href="/#timeline" className="nav-link">
            <TerminalSquare />
            事件时间线
          </a>
        </nav>
        <div className="sidebar-footer">
          <span className="dot neutral" />
          内存存储
          <small>
            3 NODES · 1 PROCESS
            <br />
            MIT 6.5840 / LEARNING DEMO
          </small>
        </div>
      </aside>
      <div className="workspace">
        <header className="topbar">
          <div className="breadcrumb">
            工作空间 <span>/</span> Raft 集群
          </div>
          <SessionMenu />
        </header>
        <main>
          <Outlet />
        </main>
        <footer className="page-footer">
          <span>真实共识 · 共享观察 · 内存状态</span>
          <span>6.5840 / KVSERVER DEMO</span>
        </footer>
      </div>
    </div>
  );
}
