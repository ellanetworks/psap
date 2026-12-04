import { useState } from "react";
import {
  Box,
  Checkbox,
  FormControlLabel,
  TextField,
  Typography,
} from "@mui/material";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import CallMap from "@/components/CallMap";
import EditDialog from "@/components/EditDialog";
import type { Shape } from "@/queries/calls";
import {
  setIncidentLocation,
  type CivicElement,
  type Incident,
  type LocationSource,
} from "@/queries/incidents";
import {
  ADDRESS_FIELDS,
  civicFromForm,
  formatCivic,
  formFromCivic,
  type AddressForm,
} from "@/utils/civic";
import { centroid } from "@/utils/shapes";

export interface LocationDraft {
  shape: Shape | null;
  civic: CivicElement[];
  verified: boolean;
  source: LocationSource;
}

const PAIR = /^\s*(-?\d+(?:\.\d+)?)\s*[,;\s]\s*(-?\d+(?:\.\d+)?)\s*$/;
const COUNTRY = /^[A-Z]{2}$/;
const round = (n: number) => String(Math.round(n * 1e6) / 1e6);

function parse(value: string, min: number, max: number): number | null {
  if (value.trim() === "") return null;
  const n = Number(value);
  return Number.isFinite(n) && n >= min && n <= max ? n : Number.NaN;
}

export default function EmergencyLocationDialog({
  incident,
  draft,
  context,
  onClose,
}: {
  incident: Incident;
  draft: LocationDraft;
  context: Shape[];
  onClose: () => void;
}) {
  const client = useQueryClient();
  const start = formFromCivic(draft.civic);
  const at = draft.shape ? centroid(draft.shape) : undefined;
  const [form, setForm] = useState<AddressForm>(start.form);
  const [shape, setShape] = useState<Shape | null>(draft.shape);
  const [lat, setLat] = useState(at ? round(at.latitude) : "");
  const [lon, setLon] = useState(at ? round(at.longitude) : "");
  const [alt, setAlt] = useState(
    at?.altitude === undefined ? "" : String(at.altitude),
  );
  const [verified, setVerified] = useState(draft.verified);

  const latitude = parse(lat, -90, 90);
  const longitude = parse(lon, -180, 180);
  const altitude = parse(alt, -1e6, 1e6);
  const coordinates =
    latitude !== null &&
    longitude !== null &&
    !Number.isNaN(latitude) &&
    !Number.isNaN(longitude);
  const partial = (latitude === null) !== (longitude === null);
  const civic = civicFromForm(form, start.extra);
  const country = form.country.trim();
  const valid =
    (coordinates || civic.length > 0) &&
    !partial &&
    !Number.isNaN(latitude) &&
    !Number.isNaN(longitude) &&
    !Number.isNaN(altitude) &&
    (country === "" || COUNTRY.test(country));

  const point = (la: string, lo: string, al: string) => {
    setVerified(false);
    const a = parse(la, -90, 90);
    const o = parse(lo, -180, 180);
    const h = parse(al, -1e6, 1e6);
    if (a === null || o === null || Number.isNaN(a) || Number.isNaN(o)) {
      setShape(null);
      return;
    }
    setShape({
      type: "Point",
      positions: [
        {
          latitude: a,
          longitude: o,
          ...(h !== null && !Number.isNaN(h) && { altitude: h }),
        },
      ],
    });
  };

  const save = useMutation({
    mutationFn: () =>
      setIncidentLocation(incident.id, {
        shape: coordinates ? shape : null,
        civic,
        verified,
        source: draft.source,
      }),
    onSuccess: () => {
      void client.invalidateQueries({ queryKey: ["incidents"] });
      onClose();
    },
  });

  const field = (name: keyof AddressForm, label: string) => (
    <TextField
      key={name}
      label={label}
      size="small"
      value={form[name]}
      onChange={(e) => {
        setVerified(false);
        setForm({
          ...form,
          [name]:
            name === "country" ? e.target.value.toUpperCase() : e.target.value,
        });
      }}
      error={name === "country" && country !== "" && !COUNTRY.test(country)}
      helperText={name === "country" ? "Two letters, e.g. CA" : undefined}
      slotProps={{ htmlInput: { maxLength: name === "country" ? 2 : 256 } }}
      sx={{ gridColumn: name === "LOC" ? "1 / -1" : undefined }}
    />
  );

  return (
    <EditDialog
      title={
        incident.location
          ? "Change emergency location"
          : "Set emergency location"
      }
      valid={valid}
      pending={save.isPending}
      error={save.error}
      onSubmit={() => save.mutate()}
      onClose={onClose}
      submitLabel="Save"
      pendingLabel="Saving…"
      failure="Could not save the emergency location"
      fixedHeight
    >
      <Typography variant="subtitle2" component="h3">
        Address
      </Typography>
      <Box
        sx={{
          display: "grid",
          gap: 1.5,
          gridTemplateColumns: { xs: "1fr", sm: "1fr 1fr" },
        }}
      >
        {ADDRESS_FIELDS.map((f) => field(f.name, f.label))}
      </Box>
      <Typography variant="subtitle2" component="h3">
        Coordinates
      </Typography>
      <Box
        sx={{
          display: "grid",
          gap: 1.5,
          gridTemplateColumns: { xs: "1fr", sm: "1fr 1fr 1fr" },
        }}
      >
        <TextField
          label="Latitude"
          size="small"
          value={lat}
          error={Number.isNaN(latitude) || (partial && latitude === null)}
          onChange={(e) => {
            const pair = PAIR.exec(e.target.value);
            if (pair) {
              setLat(pair[1]);
              setLon(pair[2]);
              point(pair[1], pair[2], alt);
              return;
            }
            setLat(e.target.value);
            point(e.target.value, lon, alt);
          }}
        />
        <TextField
          label="Longitude"
          size="small"
          value={lon}
          error={Number.isNaN(longitude) || (partial && longitude === null)}
          onChange={(e) => {
            setLon(e.target.value);
            point(lat, e.target.value, alt);
          }}
        />
        <TextField
          label="Altitude (m)"
          size="small"
          value={alt}
          error={Number.isNaN(altitude)}
          onChange={(e) => {
            setAlt(e.target.value);
            point(lat, lon, e.target.value);
          }}
        />
      </Box>
      <CallMap
        shapes={context}
        emergency={coordinates ? shape : null}
        fitKey={`dialog-${context.length}`}
        height={240}
        onPick={(la, lo) => {
          setLat(round(la));
          setLon(round(lo));
          point(round(la), round(lo), alt);
        }}
      />
      <Typography variant="body2" color="textSecondary">
        Click the map to place the emergency location, or paste “lat, lon” into
        Latitude.
      </Typography>
      {civic.length > 0 && (
        <Typography variant="body2">Address: {formatCivic(civic)}</Typography>
      )}
      <FormControlLabel
        control={
          <Checkbox
            checked={verified}
            onChange={(e) => setVerified(e.target.checked)}
          />
        }
        label="Confirmed with the caller"
      />
    </EditDialog>
  );
}
