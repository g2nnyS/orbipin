import { NavLink, Outlet } from "react-router-dom";
import { Boxes, LayoutDashboard, ListTree, LogOut, Moon, Settings, Smartphone, Sun } from "lucide-react";
import { useEffect, useState } from "react";
import type { ReactNode } from "react";
import { cn } from "@/lib/utils";
import { t } from "@/lib/i18n";
import { DEMO_MODE } from "@/lib/mock";
import { useConnected } from "@/lib/realtime";

const nav = [
  { to: "/programs", label: "Programs", icon: Boxes },
  { to: "/surfaces", label: "Surfaces", icon: LayoutDashboard },
  { to: "/devices", label: "Devices", icon: Smartphone },
  { to: "/events", label: "Events", icon: ListTree },
  { to: "/settings", label: "Settings", icon: Settings },
];

function NavItems() {
  return (
    <nav className="flex flex-col gap-0.5" aria-label={t("Primary")}>
      {nav.map((item) => {
        const Icon = item.icon;
        return (
          <NavLink
            key={item.to}
            to={item.to}
            className={({ isActive }) =>
              cn(
                "flex h-8 items-center gap-2 rounded-md px-2.5 text-sm transition-colors",
                isActive
                  ? "bg-muted font-medium text-foreground"
                  : "text-muted-foreground hover:bg-muted/60 hover:text-foreground",
              )
            }
          >
            <Icon className="size-4" strokeWidth={1.8} />
            {t(item.label)}
          </NavLink>
        );
      })}
    </nav>
  );
}

export function AppShell({ onSignOut }: { onSignOut: () => void }) {
  const connected = useConnected();
  const [dark, setDark] = useState(() => document.documentElement.classList.contains("dark"));

  useEffect(() => {
    document.documentElement.classList.toggle("dark", dark);
  }, [dark]);

  const toggleTheme = () => {
    const next = !dark;
    setDark(next);
    localStorage.setItem("orbipin.theme", next ? "dark" : "light");
  };

  return (
    <div className="flex h-full min-h-0">
      <aside className="hidden w-[216px] shrink-0 flex-col border-r border-border bg-background md:flex">
        <div className="flex h-14 items-center gap-2 px-4">
          <span className="text-sm font-semibold tracking-tight">OrbiPin</span>
          {DEMO_MODE ? (
            <span className="rounded border border-border px-1.5 py-0.5 text-[10px] font-medium leading-none text-muted-foreground" title={t("Demo data")}>
              Demo
            </span>
          ) : null}
        </div>
        <div className="flex-1 overflow-y-auto px-2.5 py-2">
          <NavItems />
        </div>
        <div className="flex flex-col gap-1 border-t border-border p-2.5">
          <div className="flex items-center gap-2 px-2.5 py-1 text-xs text-muted-foreground">
            <span
              className={cn("size-1.5 rounded-full", connected ? "bg-success" : "bg-muted-foreground/50")}
              aria-hidden
            />
            {connected ? t("Live") : t("Reconnecting")}
          </div>
          <div className="flex items-center gap-1">
            <button
              type="button"
              onClick={toggleTheme}
              aria-label={dark ? t("Switch to light mode") : t("Switch to dark mode")}
              title={dark ? t("Light mode") : t("Dark mode")}
              className="inline-flex h-8 flex-1 items-center gap-2 rounded-md px-2.5 text-xs text-muted-foreground hover:bg-muted hover:text-foreground"
            >
              {dark ? <Sun className="size-3.5" /> : <Moon className="size-3.5" />}
              {dark ? t("Light") : t("Dark")}
            </button>
            {DEMO_MODE ? null : (
              <button
                type="button"
                onClick={onSignOut}
                aria-label={t("Sign out")}
                title={t("Sign out")}
                className="inline-flex h-8 w-8 items-center justify-center rounded-md text-muted-foreground hover:bg-muted hover:text-foreground"
              >
                <LogOut className="size-3.5" />
              </button>
            )}
          </div>
        </div>
      </aside>

      <div className="flex min-w-0 flex-1 flex-col">
        <header className="flex h-12 items-center justify-between border-b border-border px-4 md:hidden">
          <span className="flex items-center gap-2 text-sm font-semibold">
            OrbiPin
            {DEMO_MODE ? (
              <span className="rounded border border-border px-1.5 py-0.5 text-[10px] font-medium leading-none text-muted-foreground">Demo</span>
            ) : null}
          </span>
          <div className="flex items-center gap-1">
            <span
              className={cn("mr-1 size-1.5 rounded-full", connected ? "bg-success" : "bg-muted-foreground/50")}
              aria-label={connected ? t("Live") : t("Reconnecting")}
            />
            <button
              type="button"
              onClick={toggleTheme}
              aria-label={t("Toggle theme")}
              className="inline-flex h-8 w-8 items-center justify-center rounded-md text-muted-foreground hover:bg-muted"
            >
              {dark ? <Sun className="size-4" /> : <Moon className="size-4" />}
            </button>
            {DEMO_MODE ? null : (
              <button
                type="button"
                onClick={onSignOut}
                aria-label={t("Sign out")}
                className="inline-flex h-8 w-8 items-center justify-center rounded-md text-muted-foreground hover:bg-muted"
              >
                <LogOut className="size-4" />
              </button>
            )}
          </div>
        </header>
        <div className="flex gap-1 overflow-x-auto border-b border-border px-3 py-2 md:hidden">
          {nav.map((item) => {
            const Icon = item.icon;
            return (
              <NavLink
                key={item.to}
                to={item.to}
                className={({ isActive }) =>
                  cn(
                    "inline-flex h-7 shrink-0 items-center gap-1.5 rounded-md px-2.5 text-xs",
                    isActive ? "bg-muted font-medium text-foreground" : "text-muted-foreground",
                  )
                }
              >
                <Icon className="size-3.5" strokeWidth={1.8} />
                {t(item.label)}
              </NavLink>
            );
          })}
        </div>

        <main className="min-h-0 flex-1 overflow-y-auto">
          <div className="mx-auto w-full max-w-[1180px] px-4 py-5 md:px-8 md:py-7">
            <Outlet />
          </div>
        </main>
      </div>
    </div>
  );
}

export function PageHeader({ title, children }: { title: string; children?: ReactNode }) {
  return (
    <div className="mb-5 flex min-h-8 flex-wrap items-center justify-between gap-3">
      <h1 className="text-base font-medium tracking-tight">{t(title)}</h1>
      {children ? <div className="flex flex-wrap items-center gap-2">{children}</div> : null}
    </div>
  );
}
