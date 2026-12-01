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
}

export function KpiCard({
  title,
  hint,
  value,
  caption,
  to,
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
