import { Box, Chip, Tooltip, type ChipProps } from "@mui/material";
import {
  ACCOUNT_LABELS,
  smscStatus,
  type SMSC,
  type SMSCStatus,
} from "@/queries/smscs";

const LABELS: Record<SMSCStatus, string> = {
  disabled: "Disabled",
  bound: "Bound",
  partly_bound: "Partly bound",
  connecting: "Connecting",
  disconnected: "Disconnected",
};

const COLORS: Record<SMSCStatus, ChipProps["color"]> = {
  disabled: "default",
  bound: "success",
  partly_bound: "warning",
  connecting: "warning",
  disconnected: "error",
};

export default function SMSCStatusChip({ smsc }: { smsc: SMSC }) {
  const status = smscStatus(smsc);
  const chip = (
    <Chip
      label={LABELS[status]}
      color={COLORS[status]}
      size="small"
      variant={status === "disabled" ? "outlined" : "filled"}
    />
  );

  if (smsc.sessions.length === 0) return chip;

  return (
    <Tooltip
      arrow
      describeChild
      title={
        <Box component="ul" sx={{ m: 0, pl: 2 }}>
          {smsc.sessions.map((s) => (
            <li key={`${s.account}-${s.address}`}>
              {ACCOUNT_LABELS[s.account]} · {s.address}: {s.status}
              {s.last_error && ` (${s.last_error})`}
            </li>
          ))}
        </Box>
      }
    >
      {chip}
    </Tooltip>
  );
}
