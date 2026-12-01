export const splitList = (value: string): string[] =>
  value
    .split(/[\s,]+/)
    .map((s) => s.trim())
    .filter((s) => s !== "");

export const NAME_PATTERN = /^[a-z0-9]([a-z0-9-]*[a-z0-9])?$/;

export const validName = (name: string) =>
  name.length <= 63 && NAME_PATTERN.test(name);

export const validNumbers = (numbers: string[]) =>
  numbers.length <= 16 &&
  numbers.every((n) => /^[0-9]{1,20}$/.test(n)) &&
  new Set(numbers).size === numbers.length;

export const validAddress = (address: string) => {
  const m = /^(.+):([0-9]{1,5})$/.exec(address);
  if (!m) return false;
  const port = Number(m[2]);
  return port >= 1 && port <= 65535;
};

export const printable = (value: string) => /^[\x20-\x7e]*$/.test(value);

const IPV4_CIDR = /^(\d{1,3}\.){3}\d{1,3}\/(\d|[12]\d|3[0-2])$/;
const IPV6_CIDR = /^[0-9a-fA-F:.]+\/(\d|[1-9]\d|1[01]\d|12[0-8])$/;

export const validCIDR = (cidr: string) =>
  (IPV4_CIDR.test(cidr) &&
    cidr
      .split("/")[0]
      .split(".")
      .every((o) => Number(o) <= 255)) ||
  (IPV6_CIDR.test(cidr) && cidr.includes(":"));
