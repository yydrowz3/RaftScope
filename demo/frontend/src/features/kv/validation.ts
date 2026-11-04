const encoder = new TextEncoder();
export const bytes = (value: string) => encoder.encode(value).length;
export function validateKey(value: string) {
  return !value ? "请输入键" : bytes(value) > 256 ? "键最多 256 UTF-8 字节" : undefined;
}
export function validateValue(value: string) {
  return bytes(value) > 1024 ? "值最多 1024 UTF-8 字节" : undefined;
}
export function validateVersion(value: string) {
  if (!/^(0|[1-9][0-9]*)$/.test(value)) return "版本必须是规范十进制字符串，不含符号或前导零";
  if (value.length > 20 || BigInt(value) > 18446744073709551615n)
    return "版本不能超过 18446744073709551615";
  return undefined;
}
