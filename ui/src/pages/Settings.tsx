import { useState, type SyntheticEvent } from "react";
import {
  Alert,
  Box,
  Button,
  Card,
  CardContent,
  CircularProgress,
  TextField,
  Typography,
} from "@mui/material";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import PageHeader from "@/components/PageHeader";
import { useSnackbar } from "@/contexts/SnackbarContext";
import {
  getRetention,
  MAX_RETENTION_CALLS,
  MAX_RETENTION_DAYS,
  updateRetention,
  type Retention,
} from "@/queries/settings";

export default function Settings() {
  const retention = useQuery({
    queryKey: ["retention"],
    queryFn: getRetention,
  });

  return (
    <Box>
      <PageHeader id="settings" title="Settings" />
      {retention.isError && (
        <Alert severity="error">{retention.error.message}</Alert>
      )}
      {retention.isPending ? (
        <CircularProgress aria-label="Loading" />
      ) : (
        retention.data && <RetentionForm initial={retention.data} />
      )}
    </Box>
  );
}

function RetentionForm({ initial }: { initial: Retention }) {
  const client = useQueryClient();
  const { showSnackbar } = useSnackbar();
  const [days, setDays] = useState(String(initial.max_age_days));
  const [calls, setCalls] = useState(String(initial.max_calls));

  const save = useMutation({
    mutationFn: updateRetention,
    onSuccess: (r) => {
      client.setQueryData(["retention"], r);
      showSnackbar("Retention saved", "success");
    },
  });

  const daysError = outOfRange(days, MAX_RETENTION_DAYS);
  const callsError = outOfRange(calls, MAX_RETENTION_CALLS);

  const submit = (e: SyntheticEvent) => {
    e.preventDefault();
    save.mutate({ max_age_days: Number(days), max_calls: Number(calls) });
  };

  return (
    <Card variant="outlined">
      <CardContent component="form" onSubmit={submit} aria-label="Retention">
        <Typography variant="h6" component="h2">
          Retention
        </Typography>
        <Typography variant="body2" color="textSecondary" sx={{ mb: 2 }}>
          Records older than the maximum age, and calls beyond the maximum
          count, are deleted.
        </Typography>
        {save.isError && (
          <Alert severity="error" sx={{ mb: 2 }}>
            {save.error.message}
          </Alert>
        )}
        <Box sx={{ display: "flex", gap: 2, flexWrap: "wrap" }}>
          <TextField
            label="Maximum age (days)"
            type="number"
            value={days}
            onChange={(e) => setDays(e.target.value)}
            error={daysError !== ""}
            helperText={daysError}
          />
          <TextField
            label="Maximum calls"
            type="number"
            value={calls}
            onChange={(e) => setCalls(e.target.value)}
            error={callsError !== ""}
            helperText={callsError}
          />
        </Box>
        <Button
          type="submit"
          variant="contained"
          sx={{ mt: 2 }}
          disabled={daysError !== "" || callsError !== "" || save.isPending}
        >
          Save
        </Button>
      </CardContent>
    </Card>
  );
}

function outOfRange(value: string, max: number): string {
  const n = Number(value);
  if (value === "" || !Number.isInteger(n) || n < 1 || n > max) {
    return `Between 1 and ${max}`;
  }
  return "";
}
