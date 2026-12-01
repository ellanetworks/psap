import {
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
import type { PDU, Text } from "@/queries/texts";
import { formatTimestamp } from "@/utils/dates";

const hex = (n: number) => `0x${n.toString(16).padStart(2, "0").toUpperCase()}`;

const address = (a: PDU["source"]) =>
  `${a.addr || "—"} (TON ${a.ton}, NPI ${a.npi})`;

function Row({ label, value }: { label: string; value: string }) {
  return (
    <TableRow>
      <TableCell component="th" sx={{ fontWeight: 600, width: "40%" }}>
        {label}
      </TableCell>
      <TableCell sx={{ overflowWrap: "anywhere", fontFamily: "monospace" }}>
        {value}
      </TableCell>
    </TableRow>
  );
}

function pduRows(p: PDU): [string, string][] {
  const rows: [string, string][] = [
    ["Command", p.command],
    ["Source", address(p.source)],
    ["Destination", address(p.destination)],
    ["esm_class", hex(p.esm_class)],
    ["protocol_id", hex(p.protocol_id)],
    ["priority_flag", String(p.priority_flag)],
    ["registered_delivery", String(p.registered_delivery)],
    ["data_coding", hex(p.data_coding)],
    ["User data", p.user_data || "—"],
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
  if (p.peer) rows.push(["SMSC node", p.peer]);
  return rows;
}

export default function TextDetailsDialog({
  text,
  onClose,
}: {
  text: Text;
  onClose: () => void;
}) {
  const summary: [string, string][] = [
    ["Time", formatTimestamp(text.created_at)],
    ["Direction", text.direction === "in" ? "Received" : "Sent"],
    ["Status", text.status],
    ["SMSC", text.smsc],
    ["Encoding", text.encoding],
  ];
  if (text.error) summary.push(["Error", text.error]);
  for (const p of text.parts) {
    summary.push([
      `Part ${p.part}`,
      `${p.status}${p.message_id ? ` · message_id ${p.message_id}` : ""}${p.error ? ` · ${p.error}` : ""}`,
    ]);
  }

  return (
    <Dialog open onClose={onClose} fullWidth maxWidth="sm">
      <DialogTitle>Text {text.id}</DialogTitle>
      <DialogContent dividers>
        <Table size="small" aria-label="Summary">
          <TableBody>
            {summary.map(([label, value]) => (
              <Row key={label} label={label} value={value} />
            ))}
          </TableBody>
        </Table>
        {text.pdus.map((p, i) => (
          <Box key={i} sx={{ mt: 3 }}>
            <Typography variant="subtitle2" component="h3" sx={{ mb: 1 }}>
              {text.pdus.length > 1 ? `PDU ${i + 1}` : "PDU"}
            </Typography>
            <Table size="small" aria-label={`PDU ${i + 1}`}>
              <TableBody>
                {pduRows(p).map(([label, value]) => (
                  <Row key={label} label={label} value={value} />
                ))}
              </TableBody>
            </Table>
          </Box>
        ))}
      </DialogContent>
      <DialogActions>
        <Button onClick={onClose}>Close</Button>
      </DialogActions>
    </Dialog>
  );
}
