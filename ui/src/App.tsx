import type { ReactElement } from "react";
import { Navigate, Route, Routes } from "react-router-dom";
import Layout from "@/components/Layout";
import { AuthProvider, useAuth, type Permission } from "@/contexts/AuthContext";
import { QueueProvider } from "@/contexts/QueueContext";
import { VoiceProvider } from "@/contexts/VoiceContext";
import CallTakers from "@/pages/CallTakers";
import Connections from "@/pages/Connections";
import Dashboard from "@/pages/Dashboard";
import Incident from "@/pages/Incident";
import Incidents from "@/pages/Incidents";
import Initialize from "@/pages/Initialize";
import Login from "@/pages/Login";
import Profile from "@/pages/Profile";
import SingleSignOn from "@/pages/SingleSignOn";
import UserDetail from "@/pages/UserDetail";
import AuditLogs from "@/pages/AuditLogs";
import Users from "@/pages/Users";

export default function App() {
  return (
    <Routes>
      <Route path="/login" element={<Login />} />
      <Route path="/initialize" element={<Initialize />} />
      <Route
        path="*"
        element={
          <AuthProvider>
            <VoiceProvider>
              <QueueProvider>
                <Layout>
                  <Pages />
                </Layout>
              </QueueProvider>
            </VoiceProvider>
          </AuthProvider>
        }
      />
    </Routes>
  );
}

const pages: { path: string; element: ReactElement; permission: Permission }[] =
  [
    {
      path: "/dashboard",
      element: <Dashboard />,
      permission: "settings:update",
    },
    {
      path: "/incidents",
      element: <Incidents />,
      permission: "incidents:handle",
    },
    {
      path: "/incidents/:id",
      element: <Incident />,
      permission: "incidents:handle",
    },
    {
      path: "/connections",
      element: <Connections />,
      permission: "settings:update",
    },
    {
      path: "/connections/:tab",
      element: <Connections />,
      permission: "settings:update",
    },
    {
      path: "/call-takers",
      element: <CallTakers />,
      permission: "user:admin",
    },
    { path: "/users", element: <Users />, permission: "user:admin" },
    { path: "/audit-logs", element: <AuditLogs />, permission: "audit:read" },
    {
      path: "/single-sign-on",
      element: <SingleSignOn />,
      permission: "oidc:read",
    },
    {
      path: "/users/:email",
      element: <UserDetail />,
      permission: "user:admin",
    },
  ];

export const homePath = (auth: { can: (p: Permission) => boolean }) =>
  auth.can("settings:update") ? "/dashboard" : "/incidents";

function Pages() {
  const auth = useAuth();

  return (
    <Routes>
      {pages
        .filter(({ permission }) => auth.can(permission))
        .map(({ path, element }) => (
          <Route key={path} path={path} element={element} />
        ))}
      <Route path="/profile" element={<Profile />} />
      <Route path="*" element={<Navigate to={homePath(auth)} replace />} />
    </Routes>
  );
}
