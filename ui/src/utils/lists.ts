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
