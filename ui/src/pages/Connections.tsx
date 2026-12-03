import type { SyntheticEvent } from "react";
import { Box, Tab, Tabs } from "@mui/material";
import { Navigate, useNavigate, useParams } from "react-router-dom";
import PageHeader from "@/components/PageHeader";
import SIPTrunks from "@/pages/SIPTrunks";
import SMSCs from "@/pages/SMSCs";

const TABS = ["sip-trunks", "smscs"] as const;

type TabKey = (typeof TABS)[number];

export default function Connections() {
  const navigate = useNavigate();
  const { tab } = useParams<{ tab: string }>();

  if (!(TABS as readonly string[]).includes(tab ?? "")) {
    return <Navigate to="/connections/sip-trunks" replace />;
  }

  return (
    <Box>
      <PageHeader
        id="connections"
        title="Connections"
        description="The networks that send emergency calls and texts to this PSAP."
      />
      <Tabs
        value={tab as TabKey}
        onChange={(_: SyntheticEvent, next: TabKey) =>
          void navigate(`/connections/${next}`)
        }
        aria-label="Connection types"
        sx={{ borderBottom: 1, borderColor: "divider", mb: 3 }}
      >
        <Tab value="sip-trunks" label="SIP Trunks" />
        <Tab value="smscs" label="SMSCs" />
      </Tabs>
      {tab === "sip-trunks" ? <SIPTrunks /> : <SMSCs />}
    </Box>
  );
}
