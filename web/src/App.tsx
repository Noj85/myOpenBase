import { useEffect } from "react"
import { Navigate, Route, Routes, useLocation, useNavigate } from "react-router-dom"
import { onUnauthorized } from "./api"
import { Boot, HomePage, LoginPage, SetupPage } from "./pages/Home"
import { Shell } from "./components/Shell"
import { ConnectPage, LogsPage, OverviewPage, SettingsPage } from "./pages/Project"
import { SqlPage } from "./pages/Sql"
import { MigrationsPage } from "./pages/Migrations"
import { BackupsPage } from "./pages/Backups"
import { AccountPage, AuditPage } from "./pages/Account"
import { ServerPage } from "./pages/Server"

function SessionWatch() {
  const navigate = useNavigate()
  const location = useLocation()
  useEffect(() => {
    onUnauthorized(() => {
      if (location.pathname === "/login" || location.pathname === "/setup") return
      navigate("/login", { replace: true, state: { from: location.pathname + location.search, signedOut: true } })
    })
  }, [navigate, location.pathname, location.search])
  return null
}

export function App() {
  return (
    <>
    <SessionWatch />
    <Routes>
      <Route path="/setup" element={<SetupPage />} />
      <Route path="/login" element={<LoginPage />} />
      <Route element={<Boot><Shell /></Boot>}>
        <Route path="/" element={<HomePage />} />
        <Route path="/account" element={<AccountPage />} />
        <Route path="/audit" element={<AuditPage />} />
        <Route path="/server" element={<ServerPage />} />
        <Route path="/p/:slug">
          <Route index element={<OverviewPage />} />
          <Route path="connect" element={<ConnectPage />} />
          <Route path="sql" element={<SqlPage />} />
          <Route path="migrations" element={<MigrationsPage />} />
          <Route path="logs" element={<LogsPage />} />
          <Route path="backups" element={<BackupsPage />} />
          <Route path="settings" element={<SettingsPage />} />
        </Route>
      </Route>
      <Route path="*" element={<Navigate to="/" replace />} />
    </Routes>
    </>
  )
}
