import {
  encodeEmiBinaryBody,
  isEmiBinaryDecodable,
  isEmiBinaryMedia,
} from "./emiBinary";
export type TypedRequestInit<TBody = unknown, THeaders = unknown> = Omit<
  RequestInit,
  "body" | "headers"
> & {
  body?: TBody;
  headers?: THeaders;
};
export class TypedResponse<T> extends Response {
  override json(): Promise<T> {
    return super.json();
  }
  result:
    | T
    | undefined
    | ReadableStream<Uint8Array<ArrayBuffer>>
    | null
    | string;
}
export async function fetchx<
  TResponse = unknown,
  TBody = unknown,
  THeaders = unknown,
>(
  input: RequestInfo | URL,
  init?: TypedRequestInit<TBody, THeaders>,
  ctx?: FetchxContext | null,
): Promise<TypedResponse<TResponse>> {
  let url = input.toString();
  let reqInit: TypedRequestInit<TBody, THeaders> = init || {};
  let res: TypedResponse<TResponse>;
  let fetchFn = fetch;

  if (ctx) {
    [url, reqInit] = await ctx.apply(url, reqInit);

    if (ctx.fetchOverrideFn) {
      fetchFn = ctx.fetchOverrideFn;
    }
  }
  // a dto body is sent in the emi binary encoding when Content-Type asks for it
  reqInit = encodeEmiBinaryBody(reqInit);

  res = (await fetchFn(
    url,
    reqInit as RequestInit,
  )) as TypedResponse<TResponse>;

  if (ctx) {
    res = await ctx.handle(res);
  }
  return res;
}
type DtoFactory<T> = { new (data: any): T } | ((data: any) => T);
function isConstructor<T>(fn: DtoFactory<T>): fn is { new (data: any): T } {
  return (
    typeof fn === "function" && fn.prototype && fn.prototype.constructor === fn
  );
}
/**
 * binaryType: the response dto class. An answer in the emi binary encoding
 * (Content-Type: application/x-emi-binary, sent when the request's Accept
 * asked for it) is read with its static fromBinary: the bare dto, never an
 * envelope. Without one (or for a type without the encoding) result is the
 * raw bytes, a Uint8Array.
 */
export async function handleFetchResponse<T>(
  res: TypedResponse<T>,
  dto?: DtoFactory<T>,
  onMessage?: (msg: any) => void,
  signal?: AbortSignal | null,
  binaryType?: unknown,
): Promise<{ done: Promise<void>; response: TypedResponse<T> }> {
  const ct = res.headers.get("content-type") || "";
  const cd = res.headers.get("content-disposition") || "";
  if (ct.includes("text/event-stream")) {
    return SSEFetch(res, onMessage, signal);
  }
  if (isEmiBinaryMedia(ct)) {
    const bytes = new Uint8Array(await res.arrayBuffer());
    (res as any).result = isEmiBinaryDecodable<T>(binaryType)
      ? binaryType.fromBinary(bytes)
      : bytes;
  } else if (
    cd.includes("attachment") ||
    (!ct.includes("json") && !ct.startsWith("text/"))
  ) {
    (res as any).result = res.body;
  } else if (ct.includes("application/json")) {
    const json = await res.json();
    if (dto) {
      if (isConstructor(dto)) {
        (res as any).result = new dto(json); // ✅ class constructor
      } else {
        (res as any).result = dto(json); // ✅ factory function
      }
    } else {
      (res as any).result = json;
    }
  } else {
    (res as any).result = await res.text();
  }
  return { done: Promise.resolve(), response: res as any };
}
export const SSEFetch = <T = string>(
  res: TypedResponse<T>,
  onMessage?: (ev: MessageEvent) => void,
  signal?: AbortSignal | null,
): { response: TypedResponse<T>; done: Promise<void> } => {
  if (!res.body) throw new Error("SSE requires readable body");
  const reader = res.body.getReader();
  const decoder = new TextDecoder();
  let buffer = "";
  const done = new Promise<void>((resolve, reject) => {
    function readChunk() {
      reader
        .read()
        .then(({ done: finished, value }) => {
          if (signal?.aborted) {
            reader.cancel();
            return resolve(); // resolve on abort
          }
          if (finished) return resolve(); // normal end
          buffer += decoder.decode(value, { stream: true });
          const parts = buffer.split("\n\n");
          buffer = parts.pop() || "";
          for (const part of parts) {
            let data = "";
            let event = "message";
            part.split("\n").forEach((line) => {
              if (line.startsWith("data:")) data += line.slice(5).trim();
              else if (line.startsWith("event:")) event = line.slice(6).trim();
            });
            if (data) {
              if (data === "[DONE]") return resolve();
              onMessage?.(new MessageEvent(event, { data }));
            }
          }
          readChunk();
        })
        .catch((err) => {
          if (err.name === "AbortError") resolve();
          else reject(err);
        });
    }
    readChunk();
  });
  return { response: res, done };
};
export class FetchxContext {
  constructor(
    public baseUrl: string = "",
    public defaultHeaders: Record<string, string> = {},
    public requestInterceptor?: (
      url: string,
      init: TypedRequestInit<any, any>,
    ) =>
      | Promise<[string, TypedRequestInit<any, any>]>
      | [string, TypedRequestInit<any, any>],
    public responseInterceptor?: <T>(
      res: TypedResponse<T>,
    ) => Promise<TypedResponse<T>>,
    /**
     * Overrides the browser fetch function, for different purposes. It would recieve the same first 2 arguments as fetch,
     * as well as third one of fetchx context. If you pass the fetch itself to override, it should have no effect.
     */
    public fetchOverrideFn?: (
      input: RequestInfo | URL,
      init?: TypedRequestInit,
    ) => Promise<Response>,
    /**
     * Called fresh on every request (unlike `defaultHeaders`, a plain object
     * a caller like WithFireback.tsx re-assigns once per render) - for
     * headers whose source of truth can change *synchronously*, mid-event-
     * handler, before React has re-rendered to pick it up. Workspace
     * switching is the motivating case: selectWorkspace() persists the new
     * workspace to localStorage synchronously, but only *schedules* the
     * React state update that WithFireback.tsx's render reads to rebuild
     * `defaultHeaders` - if the same click handler then calls
     * queryClient.invalidateQueries(), react-query refetches every mounted
     * query immediately, synchronously, before that re-render has happened,
     * so every one of those requests still carried the *old* workspace-id
     * header (e.g. showing root's capabilitiesTree while switching into a
     * workspace with no access to it). A function read at actual fetch time
     * has no such gap - by the time any request goes out, whatever wrote to
     * localStorage synchronously has already been observed.
     */
    public dynamicHeaders?: () => Record<string, string | undefined>,
  ) {}
  async apply(
    url: string,
    init: TypedRequestInit<any, any>,
  ): Promise<[string, TypedRequestInit<any, any>]> {
    // prefix baseUrl
    if (!/^https?:\/\//.test(url)) {
      url = this.baseUrl + url;
    }
    // merge default headers - entries with an undefined/null value are
    // dropped rather than kept, since the Fetch API's Headers constructor
    // coerces an `undefined` value to the literal string "undefined" instead
    // of omitting it (e.g. a not-yet-selected workspace-id ends up sent as
    // the header value "undefined", which a workspace-scoped endpoint reads
    // as a real, if bogus, workspace id).
    const merged: Record<string, unknown> = {
      ...(this.dynamicHeaders ? this.dynamicHeaders() : {}),
      ...this.defaultHeaders,
      ...((init.headers as object) || {}),
    };
    for (const key of Object.keys(merged)) {
      if (merged[key] === undefined || merged[key] === null) {
        delete merged[key];
      }
    }
    (init.headers as unknown) = merged;
    // call request interceptor if present
    if (this.requestInterceptor) {
      return this.requestInterceptor(url, init);
    }
    return [url, init];
  }
  async handle<T>(res: TypedResponse<T>): Promise<TypedResponse<T>> {
    if (this.responseInterceptor) {
      return this.responseInterceptor(res);
    }
    return res;
  }
  clone(overrides?: Partial<FetchxContext>): FetchxContext {
    return new FetchxContext(
      overrides?.baseUrl ?? this.baseUrl,
      { ...this.defaultHeaders, ...(overrides?.defaultHeaders || {}) },
      overrides?.requestInterceptor ?? this.requestInterceptor,
      overrides?.responseInterceptor ?? this.responseInterceptor,
      overrides?.fetchOverrideFn ?? this.fetchOverrideFn,
      overrides?.dynamicHeaders ?? this.dynamicHeaders,
    );
  }
}
export type PartialDeep<T> = {
  [P in keyof T]?: T[P] extends Array<infer U>
    ? Array<PartialDeep<U>>
    : T[P] extends object
      ? PartialDeep<T[P]>
      : T[P];
};

export type PlainOf<T> = T extends { toJSON(): infer R } ? R : T;
