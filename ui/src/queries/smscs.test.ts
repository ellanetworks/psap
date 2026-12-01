import { describe, expect, it } from "vitest";
import { NO_TLS, smscStatus, type Session, type SMSC } from "@/queries/smscs";

const session = (status: Session["status"]): Session => ({
  account: "texts",
  address: "a:1",
  status,
  since: "",
  smsc_system_id: "",
  last_error: "",
  last_error_at: null,
  next_attempt: null,
});

const smsc = (enabled: boolean, ...sessions: Session[]): SMSC => ({
  name: "s",
  enabled,
  addresses: ["a:1"],
  texts: { system_id: "tcc", password: "" },
  aml: null,
  tls: NO_TLS,
  sessions,
  created_at: "",
});

describe("smscStatus", () => {
  it("summarizes the sessions", () => {
    expect(smscStatus(smsc(false))).toBe("disabled");
    expect(smscStatus(smsc(true, session("bound"), session("bound")))).toBe(
      "bound",
    );
    expect(
      smscStatus(smsc(true, session("bound"), session("disconnected"))),
    ).toBe("partly_bound");
    expect(
      smscStatus(smsc(true, session("connecting"), session("disconnected"))),
    ).toBe("connecting");
    expect(smscStatus(smsc(true, session("disconnected")))).toBe(
      "disconnected",
    );
    expect(smscStatus(smsc(true))).toBe("disconnected");
  });
});
