const encoder = new TextEncoder();
export const bytes = (value: string) => encoder.encode(value).length;
export function validateKey(value: string) {
  return !value
    ? "Enter a key"
    : bytes(value) > 256
      ? "Keys must not exceed 256 UTF-8 bytes"
      : undefined;
}
export function validateValue(value: string) {
  return bytes(value) > 1024 ? "Values must not exceed 1024 UTF-8 bytes" : undefined;
}
export function validateVersion(value: string) {
  if (!/^(0|[1-9][0-9]*)$/.test(value))
    return "Version must be a decimal string without signs or leading zeros";
  if (value.length > 20 || BigInt(value) > 18446744073709551615n)
    return "Version must not exceed 18446744073709551615";
  return undefined;
}
