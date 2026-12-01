import { afterEach, describe, expect, it, vi } from "vitest";
import { ApiError, apiFetch } from "@/queries/utils";

const respond = (status: number, body?: unknown) =>
  vi.fn(
    async () =>
      new Response(body === undefined ? null : JSON.stringify(body), {
        status,
      }),
  );

describe("apiFetch", () => {
  afterEach(() => vi.unstubAllGlobals());

  it("returns the result", async () => {
    vi.stubGlobal("fetch", respond(200, { result: { a: 1 } }));

    await expect(apiFetch("/api/v1/x")).resolves.toEqual({ a: 1 });
  });

  it("sends a JSON body", async () => {
    const fetch = respond(200, { result: null });
    vi.stubGlobal("fetch", fetch);

    await apiFetch("/api/v1/x", { method: "PUT", body: { a: 1 } });

    expect(fetch).toHaveBeenCalledWith("/api/v1/x", {
      method: "PUT",
      headers: { "Content-Type": "application/json" },
      body: '{"a":1}',
    });
  });

  it("throws the API error", async () => {
    vi.stubGlobal("fetch", respond(400, { error: "max_calls is wrong" }));

    await expect(apiFetch("/api/v1/x")).rejects.toEqual(
      new ApiError("max_calls is wrong", 400),
    );
  });

  it("throws when the server cannot be reached", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(async () => {
        throw new TypeError("failed");
      }),
    );

    await expect(apiFetch("/api/v1/x")).rejects.toThrow(
      "Cannot reach the server.",
    );
  });
});
