import { useEffect, type ReactNode } from "react";
import { Box, Typography } from "@mui/material";
import { Link as RouterLink } from "react-router-dom";
import { setPageTitle } from "@/utils/title";

interface PageHeaderProps {
  id: string;
  title: string;
  badges?: ReactNode;
  count?: number;
  description?: ReactNode;
  details?: ReactNode;
  action?: ReactNode;
  filters?: ReactNode;
  parent?: { label: string; to: string };
  variant?: "page" | "section";
}

export default function PageHeader({
  id,
  title,
  badges,
  count,
  description,
  details,
  action,
  filters,
  parent,
  variant = "page",
}: PageHeaderProps) {
  const name = parent ? `${parent.label} / ${title}` : title;
  const section = variant === "section";

  useEffect(() => {
    if (!section) setPageTitle(`${name} · Ella PSAP`);
  }, [name, section]);

  return (
    <Box sx={{ mb: 3 }}>
      <Box
        sx={{
          display: "flex",
          alignItems: "center",
          justifyContent: "space-between",
          flexWrap: "wrap",
          gap: 2,
        }}
      >
        <Box
          sx={{
            display: "flex",
            alignItems: "center",
            flexWrap: "wrap",
            gap: 1.5,
            minWidth: 0,
          }}
        >
          {parent ? (
            <Typography
              id={id}
              variant="h4"
              component="h1"
              sx={{ display: "flex", alignItems: "baseline", flexWrap: "wrap" }}
            >
              <Typography
                component={RouterLink}
                to={parent.to}
                variant="h4"
                sx={{
                  color: "text.secondary",
                  textDecoration: "none",
                  "&:hover": { textDecoration: "underline" },
                }}
              >
                {parent.label}
              </Typography>
              <Typography
                component="span"
                variant="h4"
                sx={{ color: "text.secondary", mx: 1 }}
              >
                /
              </Typography>
              <Typography
                component="span"
                variant="h4"
                sx={{ overflowWrap: "anywhere" }}
              >
                {title}
              </Typography>
            </Typography>
          ) : (
            <Typography
              id={id}
              variant={section ? "h5" : "h4"}
              component={section ? "h2" : "h1"}
            >
              {count === undefined ? title : `${title} (${count})`}
            </Typography>
          )}
          {badges}
        </Box>
        {!filters && action}
      </Box>
      {description && (
        <Typography
          variant={section ? "body2" : "body1"}
          color="textSecondary"
          sx={{ mt: section ? 0.5 : 1 }}
        >
          {description}
        </Typography>
      )}
      {details && <Box sx={{ mt: 2 }}>{details}</Box>}
      {filters && (
        <Box
          data-testid="list-page-toolbar"
          sx={{
            mt: 2,
            display: "flex",
            flexDirection: { xs: "column", sm: "row" },
            alignItems: { xs: "stretch", sm: "center" },
            justifyContent: "space-between",
            gap: 2,
          }}
        >
          <Box
            sx={{
              display: "flex",
              flexDirection: { xs: "column", sm: "row" },
              alignItems: { xs: "stretch", sm: "center" },
              gap: 2,
            }}
          >
            {filters}
          </Box>
          {action}
        </Box>
      )}
    </Box>
  );
}
