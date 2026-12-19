/**
 * The emi binary encoding of a dto (application/x-emi-binary), the same bytes
 * the Go and C targets write: [bit block][numbers][strings and objects].
 *
 *  - bit block: one bit per bool (its value) and one per nullable field (it
 *    has a value), in declaration order. Bit i is byte i/8, mask 1 << (i%8).
 *  - numbers: little endian, fixed width. int/int32 4 bytes, int64 8 (exact
 *    up to 2^53 here), float32 4, float64 8. A nullable without a value takes
 *    no bytes.
 *  - strings: the UTF-8 byte length as an unsigned LEB128 varint, then the
 *    bytes. Objects: the nested dto's own message, inline.
 *
 * Generated dto classes have toBinary() / static fromBinary(), built on the
 * writer and reader below. Off with --tags no-binary.
 */
export const EMI_BINARY_CONTENT_TYPE = "application/x-emi-binary";

/** A message is too short, too long or damaged. */
export class EmiBinaryError extends Error {
  constructor(message: string) {
    super(message);
    this.name = "EmiBinaryError";
  }
}

const textEncoder = new TextEncoder();
const textDecoder = new TextDecoder("utf-8");
const TWO_32 = 4294967296;

export class EmiBinaryWriter {
  private buf: Uint8Array;
  private view: DataView;
  pos = 0;

  constructor(capacity = 64) {
    this.buf = new Uint8Array(capacity > 0 ? capacity : 64);
    this.view = new DataView(this.buf.buffer);
  }

  private room(n: number) {
    if (this.pos + n <= this.buf.length) return;
    let size = this.buf.length * 2;
    while (size < this.pos + n) size *= 2;
    const next = new Uint8Array(size);
    next.set(this.buf.subarray(0, this.pos));
    this.buf = next;
    this.view = new DataView(next.buffer);
  }

  u8(v: number) {
    this.room(1);
    this.buf[this.pos++] = v & 0xff;
  }

  /** int and int32: truncated to 32 bits, as Go and C do. */
  i32(v: number | null | undefined) {
    this.room(4);
    this.view.setInt32(this.pos, Number(v ?? 0) | 0, true);
    this.pos += 4;
  }

  i64(v: number | null | undefined) {
    const n = Math.trunc(Number(v ?? 0)) || 0;
    this.room(8);
    this.view.setUint32(this.pos, n >>> 0, true);
    this.view.setInt32(this.pos + 4, Math.floor(n / TWO_32) | 0, true);
    this.pos += 8;
  }

  f32(v: number | null | undefined) {
    this.room(4);
    this.view.setFloat32(this.pos, Number(v ?? 0), true);
    this.pos += 4;
  }

  f64(v: number | null | undefined) {
    this.room(8);
    this.view.setFloat64(this.pos, Number(v ?? 0), true);
    this.pos += 8;
  }

  uvarint(v: number) {
    while (v >= 0x80) {
      this.u8((v % 0x80) | 0x80);
      v = Math.floor(v / 0x80);
    }
    this.u8(v);
  }

  /** null and undefined are written as "". */
  str(v: string | null | undefined) {
    const bytes = textEncoder.encode(v == null ? "" : String(v));
    this.uvarint(bytes.length);
    this.room(bytes.length);
    this.buf.set(bytes, this.pos);
    this.pos += bytes.length;
  }

  /** The bytes written so far (a copy, of the exact length). */
  finish(): Uint8Array {
    return this.buf.slice(0, this.pos);
  }
}

export class EmiBinaryReader {
  private buf: Uint8Array;
  private view: DataView;
  pos = 0;

  constructor(data: Uint8Array | ArrayBuffer) {
    this.buf = data instanceof Uint8Array ? data : new Uint8Array(data);
    this.view = new DataView(this.buf.buffer, this.buf.byteOffset, this.buf.byteLength);
  }

  private need(n: number) {
    if (this.pos + n > this.buf.length) {
      throw new EmiBinaryError(
        `emi binary: ${this.buf.length} bytes, want at least ${this.pos + n}`,
      );
    }
  }

  u8(): number {
    this.need(1);
    return this.buf[this.pos++];
  }

  i32(): number {
    this.need(4);
    const v = this.view.getInt32(this.pos, true);
    this.pos += 4;
    return v;
  }

  i64(): number {
    this.need(8);
    const lo = this.view.getUint32(this.pos, true);
    const hi = this.view.getInt32(this.pos + 4, true);
    this.pos += 8;
    return hi * TWO_32 + lo;
  }

  f32(): number {
    this.need(4);
    const v = this.view.getFloat32(this.pos, true);
    this.pos += 4;
    return v;
  }

  f64(): number {
    this.need(8);
    const v = this.view.getFloat64(this.pos, true);
    this.pos += 8;
    return v;
  }

  uvarint(): number {
    let v = 0;
    let scale = 1;
    for (let i = 0; i < 8; i++) {
      const b = this.u8();
      v += (b & 0x7f) * scale;
      if (!(b & 0x80)) return v;
      scale *= 0x80;
    }
    throw new EmiBinaryError("emi binary: a length is too long");
  }

  str(): string {
    const n = this.uvarint();
    this.need(n);
    const s = textDecoder.decode(this.buf.subarray(this.pos, this.pos + n));
    this.pos += n;
    return s;
  }

  /** Throws unless every byte was read: a message is exactly one value. */
  end() {
    if (this.pos !== this.buf.length) {
      throw new EmiBinaryError(
        `emi binary: ${this.buf.length} bytes, want ${this.pos}`,
      );
    }
  }
}

/** Whether a Content-Type or Accept header value names the binary encoding. */
export function isEmiBinaryMedia(value: string | null | undefined): boolean {
  return !!value && value.includes(EMI_BINARY_CONTENT_TYPE);
}

/** A value with the binary encoding (an instance of a dto class which has it). */
export type EmiBinaryEncodable = { toBinary(): Uint8Array };

export function isEmiBinaryEncodable(v: unknown): v is EmiBinaryEncodable {
  return !!v && typeof (v as any).toBinary === "function";
}

/** A dto class which has the binary encoding (its static fromBinary). */
export type EmiBinaryDecodable<T> = { fromBinary(data: Uint8Array): T };

export function isEmiBinaryDecodable<T>(v: unknown): v is EmiBinaryDecodable<T> {
  return !!v && typeof (v as any).fromBinary === "function";
}

/** Reads one header of a RequestInit's headers, whatever their shape. */
export function emiHeaderGet(headers: unknown, name: string): string | undefined {
  if (!headers) return undefined;
  const lower = name.toLowerCase();
  if (typeof (headers as Headers).get === "function") {
    return (headers as Headers).get(name) ?? undefined;
  }
  const entries: [string, unknown][] = Array.isArray(headers)
    ? (headers as [string, unknown][])
    : Object.entries(headers as Record<string, unknown>);
  for (const [k, v] of entries) {
    if (k.toLowerCase() === lower && v != null) return String(v);
  }
  return undefined;
}

function headersToRecord(headers: unknown): Record<string, string> {
  const out: Record<string, string> = {};
  if (!headers) return out;
  if (typeof (headers as Headers).forEach === "function" && !Array.isArray(headers)) {
    (headers as Headers).forEach((v, k) => (out[k] = v));
    return out;
  }
  const entries: [string, unknown][] = Array.isArray(headers)
    ? (headers as [string, unknown][])
    : Object.entries(headers as Record<string, unknown>);
  for (const [k, v] of entries) {
    if (v != null) out[k] = String(v);
  }
  return out;
}

/**
 * Asks for the binary encoding on a request: Accept names it (a server
 * answers binary when the response type has it, json otherwise), and a body
 * which has it is sent binary with its Content-Type. A body without it is
 * left as it is (json).
 */
export function withEmiBinary<T extends { body?: unknown; headers?: unknown }>(
  init?: T,
): T {
  const next: any = { ...(init || {}) };
  const headers = headersToRecord(next.headers);
  headers["Accept"] = EMI_BINARY_CONTENT_TYPE;
  if (isEmiBinaryEncodable(next.body)) {
    next.body = next.body.toBinary();
    headers["Content-Type"] = EMI_BINARY_CONTENT_TYPE;
  }
  next.headers = headers;
  return next;
}

/**
 * fetchx calls it on every request: a body which has the binary encoding is
 * written binary when the caller set Content-Type: application/x-emi-binary
 * (the same as the Go client). Anything else is unchanged.
 */
export function encodeEmiBinaryBody<T extends { body?: unknown; headers?: unknown }>(
  init: T,
): T {
  if (
    isEmiBinaryEncodable(init.body) &&
    isEmiBinaryMedia(emiHeaderGet(init.headers, "Content-Type"))
  ) {
    return { ...init, body: init.body.toBinary() };
  }
  return init;
}
