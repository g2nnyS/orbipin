import { useCallback, useEffect, useState } from "react";
import { BrowserRouter, HashRouter, Navigate, Route, Routes } from "react-router-dom";
import { api, getToken, setToken as storeToken, type Settings } from "@/lib/api";
import { t } from "@/lib/i18n";
import { errorMessage } from "@/lib/hooks";
import { DEMO_MODE } from "@/lib/mock";
import { RealtimeProvider } from "@/lib/realtime";
import { AppShell } from "@/components/layout/AppShell";
import { Login } from "@/pages/Login";
import { ProgramsPage } from "@/pages/Programs";
import { ProgramDetailPage } from "@/pages/ProgramDetail";
import { SurfacesPage } from "@/pages/Surfaces";
import { DevicesPage } from "@/pages/Devices";
import { EventsPage } from "@/pages/Events";
import { SettingsPage } from "@/pages/Settings";

export default function App() {
  const demo = DEMO_MODE;
  const [token, setTokenState] = useState(() => (demo ? "demo-token" : getToken()));
  const [checking, setChecking] = useState(() => !demo && Boolean(getToken()));
  const [authError, setAuthError] = useState("");

  useEffect(() => {
    if (demo || !token) return;
    let alive = true;
    setChecking(true);
    api<Settings>("/api/v1/settings")
      .then(() => {
        if (alive) setChecking(false);
      })
      .catch((err: unknown) => {
        if (!alive) return;
        const status = (err as { status?: number }).status;
        storeToken("");
        setTokenState("");
        setAuthError(status === 403 ? t("Admin token required") : errorMessage(err));
        setChecking(false);
      });
    return () => {
      alive = false;
    };
  }, [token, demo]);

  const signOut = useCallback(() => {
    if (demo) return;
    storeToken("");
    setTokenState("");
    setAuthError("");
  }, [demo]);

  if (checking) {
    return <div className="flex h-full items-center justify-center text-xs text-muted-foreground">{t("Connecting…")}</div>;
  }

  if (!demo && !token) {
    return <Login initialError={authError} onConnected={() => { setAuthError(""); setTokenState(getToken()); }} />;
  }

  const Router = demo ? HashRouter : BrowserRouter;

  return (
    <RealtimeProvider token={token}>
      <Router>
        <Routes>
          <Route element={<AppShell onSignOut={signOut} />}>
            <Route index element={<Navigate to="/programs" replace />} />
            <Route path="programs" element={<ProgramsPage />} />
            <Route path="programs/:id" element={<ProgramDetailPage />} />
            <Route path="surfaces" element={<SurfacesPage />} />
            <Route path="devices" element={<DevicesPage />} />
            <Route path="events" element={<EventsPage />} />
            <Route path="settings" element={<SettingsPage />} />
            <Route path="*" element={<Navigate to="/programs" replace />} />
          </Route>
        </Routes>
      </Router>
    </RealtimeProvider>
  );
}
