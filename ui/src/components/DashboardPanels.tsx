import type { ReactNode } from "react";
import {
  Box,
  Card,
  type CardProps,
  CardActionArea,
  CardContent,
  CardHeader,
  Skeleton,
  Tooltip,
  Typography,
} from "@mui/material";
import Grid from "@mui/material/Grid";
import { Link as RouterLink } from "react-router-dom";

export const QUARTER = { xs: 12, sm: 6, md: 3 };
export const THIRD = { xs: 12, md: 4 };
export const TWO_THIRDS = { xs: 12, md: 8 };

const headerSx = {
  backgroundColor: "backgroundSubtle",
  borderTopLeftRadius: 8,
  borderTopRightRadius: 8,
  "& .MuiCardHeader-title": { fontWeight: 600, fontSize: "1rem" },
};

const titleLinkSx = {
  textDecoration: "none",
  color: "inherit",
  "&:hover": { textDecoration: "underline" },
};

interface PanelProps extends Omit<CardProps, "title"> {
  title: string;
  to?: string;
  loading?: boolean;
  error?: boolean;
  minHeight?: number;
  alignTop?: boolean;
  children?: ReactNode;
}

export function Panel({
  title,
  to,
  loading,
  error,
  minHeight = 160,
  alignTop,
  children,
  ...cardProps
}: PanelProps) {
  return (
    <Card
      {...cardProps}
      sx={{
        height: "100%",
        display: "flex",
        flexDirection: "column",
        borderRadius: 3,
        boxShadow: 2,
      }}
    >
      <CardHeader
        title={
          to ? (
            <Box component={RouterLink} to={to} sx={titleLinkSx}>
              {title}
            </Box>
          ) : (
            title
          )
        }
        slotProps={{ title: { component: "h3" } }}
        sx={headerSx}
      />
      <CardContent
        sx={{
          flexGrow: 1,
          display: "flex",
          alignItems: alignTop ? "flex-start" : "center",
          justifyContent: alignTop ? "flex-start" : "center",
          minHeight,
        }}
      >
        {loading ? (
          <Skeleton
            variant="rounded"
            width={alignTop ? "100%" : 120}
            height={alignTop ? minHeight - 32 : 40}
          />
        ) : error ? (
          <Typography variant="body2" color="error">
            Failed to load data.
          </Typography>
        ) : (
          children
        )}
      </CardContent>
    </Card>
  );
}

interface KpiCardProps {
  title: string;
  hint: string;
  value?: ReactNode;
  caption?: ReactNode;
  loading?: boolean;
  error?: boolean;
  to?: string;
  onClick?: () => void;
}

export function KpiCard({
  title,
  hint,
  value,
  caption,
  to,
  onClick,
  ...state
}: KpiCardProps) {
  const content = (
    <>
      <Box sx={{ textAlign: "center" }}>
        {typeof value === "string" ? (
          <Typography variant="h4">{value}</Typography>
        ) : (
          value
        )}
        {caption && (
          <Typography variant="body2" color="textSecondary" sx={{ mt: 1 }}>
            {caption}
          </Typography>
        )}
      </Box>
    </>
  );

  if (onClick) {
    return (
      <Tooltip title={hint} arrow describeChild>
        <CardActionArea
          onClick={onClick}
          sx={{ height: "100%", borderRadius: 3 }}
        >
          <Panel title={title} {...state}>
            {content}
          </Panel>
        </CardActionArea>
      </Tooltip>
    );
  }

  if (to) {
    return (
      <Tooltip title={hint} arrow describeChild>
        <CardActionArea
          component={RouterLink}
          to={to}
          sx={{ height: "100%", borderRadius: 3 }}
        >
          <Panel title={title} {...state}>
            {content}
          </Panel>
        </CardActionArea>
      </Tooltip>
    );
  }

  return (
    <Tooltip title={hint} arrow describeChild>
      <Panel title={title} tabIndex={0} {...state}>
        {content}
      </Panel>
    </Tooltip>
  );
}

export function Section({
  title,
  first,
  children,
}: {
  title: string;
  first?: boolean;
  children: ReactNode;
}) {
  return (
    <Box component="section" aria-label={title}>
      <Typography variant="h5" component="h2" sx={{ mt: first ? 0 : 4, mb: 2 }}>
        {title}
      </Typography>
      <Grid container spacing={4} sx={{ alignItems: "stretch" }}>
        {children}
      </Grid>
    </Box>
  );
}

export function Ratio({
  value,
  color,
}: {
  value: string;
  color?: "warning.main" | "error.main";
}) {
  return (
    <Typography variant="h4" sx={{ color }}>
      {value}
    </Typography>
  );
}

export function Stat({
  label,
  value,
  hint,
  color,
}: {
  label: string;
  value: string;
  hint?: string;
  color?: "warning.main" | "error.main";
}) {
  const stat = (
    <Box sx={{ textAlign: "center" }}>
      <Typography variant="h4" sx={{ color }}>
        {value}
      </Typography>
      <Typography variant="body2" color="textSecondary">
        {label}
      </Typography>
    </Box>
  );
  return hint ? (
    <Tooltip title={hint} arrow describeChild>
      {stat}
    </Tooltip>
  ) : (
    stat
  );
}

export type ShareColor = "success" | "warning" | "error" | "info" | "default";

export function ShareBar({
  share,
  color,
}: {
  share: number;
  color: ShareColor;
}) {
  return (
    <Box sx={{ display: "flex", alignItems: "center", gap: 1 }}>
      <Box
        aria-hidden
        sx={{
          flexGrow: 1,
          height: 8,
          borderRadius: 4,
          bgcolor: "action.hover",
          overflow: "hidden",
        }}
      >
        <Box
          sx={{
            width: `${share}%`,
            height: "100%",
            bgcolor: color === "default" ? "grey.500" : `${color}.main`,
          }}
        />
      </Box>
      <Typography
        variant="body2"
        color="textSecondary"
        sx={{ minWidth: 40, textAlign: "right" }}
      >
        {Math.round(share)}%
      </Typography>
    </Box>
  );
}
