import type { ReactElement } from "react";
import { Navigate, Route, Routes } from "react-router-dom";
import Layout from "@/components/Layout";
import { AuthProvider, useAuth, type Permission } from "@/contexts/AuthContext";
import { VoiceProvider } from "@/contexts/VoiceContext";
import CallDetail from "@/pages/CallDetail";
import Calls from "@/pages/Calls";
import Conversation from "@/pages/Conversation";
import Dashboard from "@/pages/Dashboard";
import Initialize from "@/pages/Initialize";
import Login from "@/pages/Login";
import Profile from "@/pages/Profile";
import SingleSignOn from "@/pages/SingleSignOn";
import SIPTrunks from "@/pages/SIPTrunks";
import SMSCs from "@/pages/SMSCs";
import Texts from "@/pages/Texts";
import UserDetail from "@/pages/UserDetail";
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
              <Layout>
                <Pages />
              </Layout>
            </VoiceProvider>
          </AuthProvider>
        }
      />
    </Routes>
  );
}

const pages: { path: string; element: ReactElement; permission: Permission }[] =
  [
    { path: "/dashboard", element: <Dashboard />, permission: "user:self" },
    { path: "/calls", element: <Calls />, permission: "calls:handle" },
    { path: "/calls/:id", element: <CallDetail />, permission: "calls:handle" },
    { path: "/texts", element: <Texts />, permission: "texts:handle" },
    {
      path: "/texts/:msisdn",
      element: <Conversation />,
      permission: "texts:handle",
    },
    {
      path: "/sip-trunks",
      element: <SIPTrunks />,
      permission: "settings:update",
    },
    { path: "/smscs", element: <SMSCs />, permission: "settings:update" },
    { path: "/users", element: <Users />, permission: "user:admin" },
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
      <Route path="*" element={<Navigate to="/dashboard" replace />} />
    </Routes>
  );
}
