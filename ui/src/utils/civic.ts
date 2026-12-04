const join = (parts: (string | undefined)[], sep: string) =>
  parts.filter((p) => p && p.trim() !== "").join(sep);

const SUMMARY = [
  "HNP",
  "HNO",
  "HNS",
  "PRM",
  "PRD",
  "STP",
  "RD",
  "STS",
  "POD",
  "POM",
  "RDSEC",
  "RDBR",
  "RDSUBBR",
  "NAM",
  "BLD",
  "FLR",
  "UNIT",
  "ROOM",
  "SEAT",
  "LOC",
  "A6",
  "A5",
  "A4",
  "A3",
  "A2",
  "A1",
  "PC",
  "country",
];

export function formatCivic(elements: { name: string; value: string }[]) {
  const v: Record<string, string> = {};
  for (const e of elements) {
    if (!(e.name in v)) v[e.name] = e.value;
  }
  const number = join([join([v.HNP, v.HNO], ""), v.HNS], " ");
  const road = join([v.PRM, v.PRD, v.STP, v.RD, v.STS, v.POD, v.POM], " ");
  const roads = [v.RDSUBBR, v.RDBR, v.RDSEC, road].filter(
    (r) => r && r.trim() !== "",
  );
  if (roads.length > 0) roads[0] = join([number, roads[0]], " ");
  else if (number) roads.push(number);
  const inside = join(
    [
      v.BLD,
      v.FLR && `Floor ${v.FLR}`,
      v.UNIT && `Unit ${v.UNIT}`,
      v.ROOM && `Room ${v.ROOM}`,
      v.SEAT && `Seat ${v.SEAT}`,
    ],
    ", ",
  );
  const area = join([v.A6, v.A5, v.A4, v.A3, v.A2, v.A1, v.PC], ", ");
  return join([v.NAM, inside, roads.join(", "), v.LOC, area, v.country], ", ");
}

const LABELS: Record<string, string> = {
  LMK: "Landmark",
  PLC: "Place type",
  PCN: "Postal community",
  POBOX: "PO box",
  ADDCODE: "Additional code",
  MP: "Milepost",
  PN: "Post number",
};

export function civicDetails(elements: { name: string; value: string }[]) {
  return elements
    .filter((e) => !SUMMARY.includes(e.name))
    .map((e) => `${LABELS[e.name] ?? e.name}: ${e.value}`)
    .join(" · ");
}

export const ADDRESS_FIELDS = [
  { name: "HNO", label: "Number" },
  { name: "RD", label: "Street" },
  { name: "UNIT", label: "Unit" },
  { name: "FLR", label: "Floor" },
  { name: "NAM", label: "Building or place" },
  { name: "LMK", label: "Landmark" },
  { name: "A3", label: "City" },
  { name: "A1", label: "State or province" },
  { name: "PC", label: "Postal code" },
  { name: "country", label: "Country" },
  { name: "LOC", label: "Location details" },
] as const;

export type AddressForm = Record<
  (typeof ADDRESS_FIELDS)[number]["name"],
  string
>;

const inForm = (name: string) => ADDRESS_FIELDS.some((f) => f.name === name);

export function formFromCivic(elements: { name: string; value: string }[]) {
  const form = Object.fromEntries(
    ADDRESS_FIELDS.map((f) => [f.name, ""]),
  ) as AddressForm;
  for (const e of elements) {
    if (inForm(e.name)) form[e.name as keyof AddressForm] = e.value;
  }
  return { form, extra: elements.filter((e) => !inForm(e.name)) };
}

export function civicFromForm(
  form: AddressForm,
  extra: { name: string; value: string }[] = [],
) {
  return [
    ...extra,
    ...ADDRESS_FIELDS.flatMap((f) => {
      const value = form[f.name].trim();
      return value ? [{ name: f.name, value }] : [];
    }),
  ];
}
