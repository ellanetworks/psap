import { Button, Card, CardContent, Stack, Typography } from "@mui/material";
import { useAlertSound } from "@/hooks/useAlertSound";
import { useNotificationPermission } from "@/hooks/useDesktopNotifications";

const PERMISSION_TEXT = {
  granted: "Desktop alerts are on.",
  denied:
    "Desktop alerts are blocked. Allow notifications for this site in the browser settings.",
  default: "Desktop alerts are off.",
  unsupported: "This browser cannot show desktop alerts.",
};

export default function AlertsCard() {
  const sound = useAlertSound(null);
  const { permission, request } = useNotificationPermission();

  return (
    <Card variant="outlined">
      <CardContent>
        <Typography variant="h6" component="h2" sx={{ mb: 1.5 }}>
          Alerts
        </Typography>
        <Typography variant="body2" color="textSecondary" sx={{ mb: 2 }}>
          While you are available, a waiting emergency rings, and shows a
          desktop alert when Ella PSAP is not in front.{" "}
          {PERMISSION_TEXT[permission]}
        </Typography>
        <Stack direction="row" spacing={1}>
          {permission === "default" && (
            <Button
              variant="contained"
              color="success"
              onClick={() => void request()}
            >
              Turn On Desktop Alerts
            </Button>
          )}
          <Button
            variant="outlined"
            disabled={!sound.supported}
            onClick={sound.test}
          >
            Test Sound
          </Button>
        </Stack>
      </CardContent>
    </Card>
  );
}
