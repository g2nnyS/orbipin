import { useCallback, useEffect, useState } from "react";
import { BrowserRouter, Navigate, Route, Routes } from "react-router-dom";
import { api, getToken, setToken as storeToken, type Settings } from "@/lib/api";
import { t } from "@/lib/i18n";
import { errorMessage } from "@/lib/hooks";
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
  const [token, setTokenState] = useState(() => getToken());
  const [checking, setChecking] = useState(Boolean(getToken()));
  const [authError, setAuthError] = useState("");

  useEffect(() => {
    if (!token) return;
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
  }, [token]);

  const signOut = useCallback(() => {
    storeToken("");
    setTokenState("");
    setAuthError("");
  }, []);

  if (checking) {
    return <div className="flex h-full items-center justify-center text-xs text-muted-foreground">{t("Connecting…")}</div>;
  }

  if (!token) {
    return <Login initialError={authError} onConnected={() => { setAuthError(""); setTokenState(getToken()); }} />;
  }

  return (
    <RealtimeProvider token={token}>
      <BrowserRouter>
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
      </BrowserRouter>
    </RealtimeProvider>
  );
}
