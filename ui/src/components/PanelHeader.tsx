import type { ReactNode } from "react";
import { Box, Typography } from "@mui/material";

export const PANEL_HEADER_HEIGHT = 72;

export const PANEL_SX = {
  display: "flex",
  flexDirection: "column",
  height: { xl: "100%" },
  maxHeight: { xs: 640, xl: "none" },
} as const;

export default function PanelHeader({
  title,
  subtitle,
  action,
}: {
  title: string;
  subtitle?: ReactNode;
  action?: ReactNode;
}) {
  return (
    <Box
      sx={{
        minHeight: PANEL_HEADER_HEIGHT,
        height: { sm: PANEL_HEADER_HEIGHT },
        px: 2,
        py: 1,
        borderBottom: 1,
        borderColor: "divider",
        display: "flex",
        flexWrap: { xs: "wrap", sm: "nowrap" },
        gap: 1.5,
        justifyContent: "space-between",
        alignItems: "center",
        flexShrink: 0,
      }}
    >
      <Box sx={{ minWidth: 0, flexShrink: 1 }}>
        <Typography variant="h6" component="h2">
          {title}
        </Typography>
        {subtitle && (
          <Typography variant="body2" color="textSecondary" noWrap>
            {subtitle}
          </Typography>
        )}
      </Box>
      {action && <Box sx={{ flexShrink: 0 }}>{action}</Box>}
    </Box>
  );
}
