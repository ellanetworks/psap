import { Navigate, Route, Routes } from "react-router-dom";
import Layout from "@/components/Layout";
import Conversation from "@/pages/Conversation";
import Dashboard from "@/pages/Dashboard";
import SMSCs from "@/pages/SMSCs";
import Texts from "@/pages/Texts";

export default function App() {
  return (
    <Layout>
      <Routes>
        <Route path="/dashboard" element={<Dashboard />} />
        <Route path="/texts" element={<Texts />} />
        <Route path="/texts/:msisdn" element={<Conversation />} />
        <Route path="/smscs" element={<SMSCs />} />
        <Route path="*" element={<Navigate to="/dashboard" replace />} />
      </Routes>
    </Layout>
  );
}
