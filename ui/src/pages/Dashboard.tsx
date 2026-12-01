import {
  Alert,
  Box,
  Card,
  CardContent,
  Chip,
  CircularProgress,
  Typography,
} from "@mui/material";
import { useQuery } from "@tanstack/react-query";
import PageHeader from "@/components/PageHeader";
import { getReadiness, getStatus } from "@/queries/status";

export default function Dashboard() {
  const status = useQuery({ queryKey: ["status"], queryFn: getStatus });
  const readiness = useQuery({
    queryKey: ["readiness"],
    queryFn: getReadiness,
    refetchInterval: 10000,
  });

  return (
    <Box>
      <PageHeader
        id="dashboard"
        title="Dashboard"
        description="A test Public Safety Answering Point for emergency calls and texts. Do not connect it to live emergency traffic."
      />
      {status.isError && <Alert severity="error">{status.error.message}</Alert>}
      {status.isPending ? (
        <CircularProgress aria-label="Loading" />
      ) : (
        status.data && (
          <Box
            sx={{
              display: "grid",
              gap: 2,
              gridTemplateColumns: { xs: "1fr", md: "repeat(3, 1fr)" },
            }}
          >
            <Tile label="Version" value={status.data.version} />
            <Tile
              label="Revision"
              value={status.data.revision.slice(0, 12) || "development"}
            />
            <Card variant="outlined">
              <CardContent>
                <Typography variant="body2" color="textSecondary">
                  Readiness
                </Typography>
                <Box sx={{ mt: 1 }}>
                  {readiness.data ? (
                    <Chip
                      label={readiness.data.ready ? "Ready" : "Not ready"}
                      color={readiness.data.ready ? "success" : "error"}
                    />
                  ) : (
                    <Chip label="Unknown" />
                  )}
                </Box>
              </CardContent>
            </Card>
          </Box>
        )
      )}
    </Box>
  );
}

function Tile({ label, value }: { label: string; value: string }) {
  return (
    <Card variant="outlined">
      <CardContent>
        <Typography variant="body2" color="textSecondary">
          {label}
        </Typography>
        <Typography variant="h5" sx={{ mt: 1 }}>
          {value}
        </Typography>
      </CardContent>
    </Card>
  );
}
