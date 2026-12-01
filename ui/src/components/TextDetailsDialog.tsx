import {
  Accordion,
  AccordionDetails,
  AccordionSummary,
  Box,
  Button,
  Dialog,
  DialogActions,
  DialogContent,
  DialogTitle,
  Table,
  TableBody,
  TableCell,
  TableRow,
  Typography,
} from "@mui/material";
import ExpandMoreIcon from "@mui/icons-material/ExpandMore";
import type { PDU, Text, TextStatus } from "@/queries/texts";
import { formatTimestamp } from "@/utils/dates";

const STATUS: Record<TextStatus, string> = {
  received: "Received",
  incomplete: "Received, with missing parts",
  sending: "Sending",
  sent: "Sent, not yet delivered",
  delivered: "Delivered",
  failed: "Failed",
};

const ENCODING: Record<string, string> = {
  gsm7: "GSM 7-bit",
  ucs2: "UCS-2 (Unicode)",
  ascii: "ASCII",
  latin1: "Latin-1",
  binary: "Binary",
};

const PRIORITY = ["Normal", "Interactive", "Urgent", "Emergency"];

const hex = (n: number) => `0x${n.toString(16).padStart(2, "0").toUpperCase()}`;

function Rows({ rows }: { rows: [string, string][] }) {
  return (
    <Table size="small">
      <TableBody>
        {rows.map(([label, value]) => (
          <TableRow key={label}>
            <TableCell component="th" sx={{ fontWeight: 600, width: "40%" }}>
              {label}
            </TableCell>
            <TableCell sx={{ overflowWrap: "anywhere" }}>{value}</TableCell>
          </TableRow>
        ))}
      </TableBody>
    </Table>
  );
}

function pduRows(p: PDU): [string, string][] {
  const rows: [string, string][] = [
    ["Command", p.command],
    ["Source", `${p.source.addr} (TON ${p.source.ton}, NPI ${p.source.npi})`],
    [
      "Destination",
      `${p.destination.addr} (TON ${p.destination.ton}, NPI ${p.destination.npi})`,
    ],
    ["esm_class", hex(p.esm_class)],
    ["protocol_id", hex(p.protocol_id)],
    ["priority_flag", String(p.priority_flag)],
    ["registered_delivery", String(p.registered_delivery)],
    ["data_coding", hex(p.data_coding)],
  ];
  const optional: [string, number | null][] = [
    ["user_message_reference", p.user_message_reference],
    ["sar_msg_ref_num", p.sar_msg_ref_num],
    ["sar_total_segments", p.sar_total_segments],
    ["sar_segment_seqnum", p.sar_segment_seqnum],
    ["source_port", p.source_port],
    ["destination_port", p.destination_port],
  ];
  for (const [label, value] of optional) {
    if (value !== null) rows.push([label, String(value)]);
  }
  return rows;
}

export default function TextDetailsDialog({
  text,
  onClose,
}: {
  text: Text;
  onClose: () => void;
}) {
  const received = text.direction === "in";
  const first = text.pdus[0];
  const nodes = [...new Set(text.pdus.map((p) => p.peer).filter(Boolean))];

  const summary: [string, string][] = [
    [received ? "Received" : "Sent", formatTimestamp(text.created_at)],
    ["From", received ? text.msisdn : text.number],
    ["To", received ? text.number : text.msisdn],
    [
      "Through",
      nodes.length > 0 ? `${text.smsc} (${nodes.join(", ")})` : text.smsc,
    ],
    ["Status", STATUS[text.status]],
  ];
  if (first && received) {
    summary.push([
      "Priority",
      PRIORITY[first.priority_flag] ?? String(first.priority_flag),
    ]);
  }
  summary.push(["Encoding", ENCODING[text.encoding] ?? text.encoding]);
  summary.push([
    "Parts",
    String(Math.max(text.parts.length, text.pdus.length, 1)),
  ]);
  if (text.error) summary.push(["Error", text.error]);
  for (const p of text.parts) {
    summary.push([
      `Part ${p.part}`,
      `${STATUS[p.status]}${p.error ? ` (${p.error})` : ""}`,
    ]);
  }

  return (
    <Dialog open onClose={onClose} fullWidth maxWidth="sm">
      <DialogTitle>{received ? "Received text" : "Sent text"}</DialogTitle>
      <DialogContent dividers>
        <Rows rows={summary} />
        <Accordion disableGutters variant="outlined" sx={{ mt: 3 }}>
          <AccordionSummary expandIcon={<ExpandMoreIcon />}>
            <Typography variant="subtitle2" component="h3">
              SMPP details
            </Typography>
          </AccordionSummary>
          <AccordionDetails>
            {text.pdus.map((p, i) => (
              <Box key={i} sx={{ mb: 2 }}>
                {text.pdus.length > 1 && (
                  <Typography variant="body2" sx={{ fontWeight: 600, mb: 1 }}>
                    Part {i + 1}
                  </Typography>
                )}
                <Rows
                  rows={[
                    ...pduRows(p),
                    ...(p.message_id
                      ? ([["message_id", p.message_id]] as [string, string][])
                      : []),
                  ]}
                />
              </Box>
            ))}
          </AccordionDetails>
        </Accordion>
      </DialogContent>
      <DialogActions>
        <Button onClick={onClose}>Close</Button>
      </DialogActions>
    </Dialog>
  );
}
