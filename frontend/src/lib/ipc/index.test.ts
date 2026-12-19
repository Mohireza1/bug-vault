import { describe, expect, it, vi } from "vitest";

// The generated bindings import the Wails runtime, which needs a webview.
// Tests only exercise the pure error handling, so stub the bindings out.
vi.mock("../../../bindings/bug-vault/internal/services", () => ({
  AppService: {},
  VaultService: {},
}));

import { AppError, call, toAppError } from "./index";

describe("toAppError", () => {
  it("parses the JSON produced by Go's apperr.Error", () => {
    const err = toAppError(new Error('{"kind":"not_found","message":"no such bug"}'));
    expect(err).toBeInstanceOf(AppError);
    expect(err.kind).toBe("not_found");
    expect(err.message).toBe("no such bug");
  });

  it("finds the JSON inside wrapped error text", () => {
    const err = toAppError(
      new Error('Bound method returned an error: {"kind":"io","message":"disk full"}'),
    );
    expect(err.kind).toBe("io");
    expect(err.message).toBe("disk full");
  });

  it("falls back to internal for unknown kinds and plain text", () => {
    expect(toAppError(new Error('{"kind":"weird","message":"x"}')).kind).toBe("internal");
    const plain = toAppError(new Error("boom"));
    expect(plain.kind).toBe("internal");
    expect(plain.message).toBe("boom");
  });

  it("passes an AppError through unchanged", () => {
    const original = new AppError("invalid", "bad");
    expect(toAppError(original)).toBe(original);
  });
});

describe("call", () => {
  it("returns the resolved value", async () => {
    await expect(call(Promise.resolve(42))).resolves.toBe(42);
  });

  it("rethrows rejections as AppError", async () => {
    const failing = Promise.reject(new Error('{"kind":"invalid","message":"nope"}'));
    await expect(call(failing)).rejects.toMatchObject({ kind: "invalid", message: "nope" });
  });
});
