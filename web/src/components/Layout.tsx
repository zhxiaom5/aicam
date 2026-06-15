import { useEffect, useState } from "react";
import { NavLink, Outlet, useLocation } from "react-router-dom";
import {
  LayoutDashboard,
  Search,
  CalendarDays,
  Users,
  Settings,
  ChevronLeft,
  ChevronRight,
  Monitor,
  AlertTriangle,
  ListTodo,
  PersonStanding,
} from "lucide-react";
import { getInferenceStatus, getSystemStatus } from "../lib/api";

const navItems = [
  { path: "/", label: "仪表盘", icon: LayoutDashboard },
  { path: "/search", label: "录像检索", icon: Search },
  { path: "/summary", label: "每日摘要", icon: CalendarDays },
  { path: "/persons", label: "人脸管理", icon: Users },
  { path: "/bodies", label: "人形管理", icon: PersonStanding },
  { path: "/events", label: "危险事件", icon: AlertTriangle },
  { path: "/tasks", label: "任务管理", icon: ListTodo },
  { path: "/settings", label: "系统设置", icon: Settings },
];

export default function Layout() {
  const [collapsed, setCollapsed] = useState(false);
  const [status, setStatus] = useState<any>(null);
  const [inference, setInference] = useState<any>(null);
  const location = useLocation();
  const currentPage = navItems.find((n) => n.path === location.pathname);

  useEffect(() => {
    let active = true;
    async function loadStatus() {
      const [next, nextInference] = await Promise.all([
        getSystemStatus().catch(() => null),
        getInferenceStatus().catch(() => null),
      ]);
      if (active) {
        setStatus(next);
        setInference(nextInference);
      }
    }
    void loadStatus();
    const timer = window.setInterval(() => void loadStatus(), 15000);
    return () => {
      active = false;
      window.clearInterval(timer);
    };
  }, []);

  return (
    <div style={{ display: "flex", height: "100vh", overflow: "hidden" }}>
      {/* Sidebar */}
      <aside
        style={{
          width: collapsed ? 60 : 220,
          minWidth: collapsed ? 60 : 220,
          background: "var(--bg-secondary)",
          borderRight: "1px solid var(--border-color)",
          display: "flex",
          flexDirection: "column",
          transition: "width 0.2s, min-width 0.2s",
          overflow: "hidden",
        }}
      >
        {/* Logo */}
        <div
          style={{
            height: 56,
            display: "flex",
            alignItems: "center",
            padding: "0 16px",
            gap: 10,
            borderBottom: "1px solid var(--border-color)",
            justifyContent: collapsed ? "center" : "flex-start",
          }}
        >
          <Monitor size={22} color="var(--accent-blue)" />
          {!collapsed && (
            <span
              style={{ fontWeight: 600, fontSize: 16, whiteSpace: "nowrap" }}
            >
              AiCam
            </span>
          )}
        </div>

        {/* Nav */}
        <nav style={{ flex: 1, padding: "8px 0" }}>
          {navItems.map((item) => {
            const active = item.path === location.pathname;
            return (
              <NavLink
                to={item.path}
                key={item.path}
                style={{
                  display: "flex",
                  alignItems: "center",
                  gap: 12,
                  padding: "10px 16px",
                  margin: "2px 8px",
                  borderRadius: 8,
                  textDecoration: "none",
                  color: active
                    ? "var(--accent-blue)"
                    : "var(--text-secondary)",
                  background: active ? "rgba(75,131,255,0.1)" : "transparent",
                  fontSize: 14,
                  fontWeight: active ? 500 : 400,
                  justifyContent: collapsed ? "center" : "flex-start",
                  transition: "all 0.15s",
                }}
                onMouseEnter={(e) => {
                  if (!active)
                    e.currentTarget.style.background = "var(--bg-hover)";
                }}
                onMouseLeave={(e) => {
                  if (!active) e.currentTarget.style.background = "transparent";
                }}
              >
                <item.icon size={20} />
                {!collapsed && (
                  <span style={{ whiteSpace: "nowrap" }}>{item.label}</span>
                )}
              </NavLink>
            );
          })}
        </nav>

        {/* Collapse toggle */}
        <div
          style={{
            padding: "8px",
            borderTop: "1px solid var(--border-color)",
            display: "flex",
            justifyContent: "center",
          }}
        >
          <button
            onClick={() => setCollapsed(!collapsed)}
            style={{
              background: "transparent",
              border: "none",
              color: "var(--text-muted)",
              cursor: "pointer",
              padding: 4,
              borderRadius: 4,
            }}
          >
            {collapsed ? <ChevronRight size={18} /> : <ChevronLeft size={18} />}
          </button>
        </div>
      </aside>

      {/* Main area */}
      <div
        style={{
          flex: 1,
          display: "flex",
          flexDirection: "column",
          overflow: "hidden",
        }}
      >
        {/* Header */}
        <header
          style={{
            height: 56,
            minHeight: 56,
            display: "flex",
            alignItems: "center",
            justifyContent: "space-between",
            padding: "0 24px",
            borderBottom: "1px solid var(--border-color)",
            background: "var(--bg-secondary)",
          }}
        >
          <div style={{ display: "flex", alignItems: "center", gap: 12 }}>
            <h1 style={{ fontSize: 18, fontWeight: 600, margin: 0 }}>
              {currentPage?.label || "AiCam"}
            </h1>
          </div>
          <div
            style={{
              display: "flex",
              alignItems: "center",
              gap: 20,
              fontSize: 13,
              color: "var(--text-secondary)",
            }}
          >
            {(status?.lastError || inference?.error) && (
              <span
                style={{
                  display: "flex",
                  alignItems: "center",
                  gap: 4,
                  color: "var(--accent-red)",
                }}
              >
                <AlertTriangle size={14} /> 系统警告
              </span>
            )}
            <span style={{ display: "flex", alignItems: "center", gap: 4 }}>
              <span
                style={{
                  width: 8,
                  height: 8,
                  borderRadius: "50%",
                  background: inference?.gpu
                    ? "var(--accent-green)"
                    : "var(--accent-red)",
                }}
              />
              {inference?.gpu
                ? `推理后端 ${inference?.mode || "gpu"}`
                : `GPU-only 阻塞`}
            </span>
            <span style={{ display: "flex", alignItems: "center", gap: 4 }}>
              队列 {status?.queueLength ?? 0}
            </span>
            <span style={{ color: "var(--text-muted)" }}>
              运行 {status?.uptime || "加载中"}
            </span>
          </div>
        </header>

        {/* Content */}
        <main
          style={{
            flex: 1,
            overflow: "auto",
            padding: 24,
            background: "var(--bg-primary)",
          }}
        >
          <Outlet />
        </main>
      </div>
    </div>
  );
}
