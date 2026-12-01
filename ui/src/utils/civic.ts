const join = (parts: (string | undefined)[], sep: string) =>
  parts.filter((p) => p && p.trim() !== "").join(sep);

export function formatCivic(elements: { name: string; value: string }[]) {
  const v: Record<string, string> = {};
  for (const e of elements) {
    if (!(e.name in v)) v[e.name] = e.value;
  }
  const street = join(
    [v.PRD, join([v.HNO, v.HNS], ""), v.RD, v.STS, v.POD],
    " ",
  );
  const inside = join(
    [
      v.BLD,
      v.FLR && `Floor ${v.FLR}`,
      v.UNIT && `Unit ${v.UNIT}`,
      v.ROOM && `Room ${v.ROOM}`,
    ],
    ", ",
  );
  const area = join([v.A3, v.A1, v.PC], ", ");
  return join([v.NAM, inside, street, v.LOC, area, v.country], ", ");
}
