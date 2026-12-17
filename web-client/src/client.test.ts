import { describe, expect, it } from "vitest";
import { inputAfterPermission, openApplicationMessage, testDelayResponse } from "./client";
import { SecretChannel } from "./crypto";
import { Message, PermissionInfo_Permission as Permission } from "./generated/kessoku_wire";

describe("TestDelay interoperability", () => {
  it("answers a peer delay probe without changing its measurements", () => {
    expect(testDelayResponse({
      time: 42n,
      fromClient: false,
      lastDelay: 7,
      targetBitrate: 900,
    })).toEqual({
      time: 42n,
      fromClient: false,
      lastDelay: 7,
      targetBitrate: 900,
    });
  });

  it("ignores a response to a client-originated probe", () => {
    expect(testDelayResponse({
      time: 0n,
      fromClient: true,
      lastDelay: 0,
      targetBitrate: 0,
    })).toBeUndefined();
  });
});

describe("desktop application messages", () => {
  it("ignores sealed empty records and preserves the next message", () => {
    const key = new Uint8Array(32).fill(9);
    const sender = new SecretChannel(key);
    const receiver = new SecretChannel(key);
    const message = Message.create({ testDelay: { time: 73n, fromClient: true } });
    for (let i = 0; i < 2; i++) {
      const empty = sender.seal(new Uint8Array());
      expect(empty.byteLength).toBe(16);
      expect(openApplicationMessage(receiver, empty)).toBeUndefined();
    }
    const next = sender.seal(Message.encode(message).finish());
    expect(openApplicationMessage(receiver, next)?.testDelay).toEqual(message.testDelay);
  });

  it("does not treat missing ciphertext or an unknown field as a desktop no-op", () => {
    const key = new Uint8Array(32).fill(9);
    const sender = new SecretChannel(key);
    const receiver = new SecretChannel(key);
    expect(() => openApplicationMessage(receiver, new Uint8Array())).toThrow();
    const unknown = sender.seal(Uint8Array.of(0xf8, 0x07, 1));
    expect(() => openApplicationMessage(receiver, unknown)).toThrow(/Unsupported application message/);
  });
});

describe("desktop permission notices", () => {
  it("honors keyboard and pointer restrictions independently of optional services", () => {
    const deny = Message.decode(Uint8Array.of(0x9a, 0x01, 2, 0x32, 0));
    expect(inputAfterPermission(true, deny.misc!)).toBe(false);
    for (const permission of [Permission.Clipboard, Permission.Audio, Permission.File, Permission.Restart,
      Permission.Recording, Permission.BlockInput, Permission.PrivacyMode]) {
      const msg = Message.create({ misc: { permissionInfo: { permission, enabled: true } } });
      const notice = Message.decode(Message.encode(msg).finish()).misc!;
      expect(inputAfterPermission(false, notice)).toBe(false);
      expect(inputAfterPermission(true, notice)).toBe(true);
    }
    expect(inputAfterPermission(false, { permissionInfo: { permission: Permission.Keyboard, enabled: true } })).toBe(true);
  });

  it("rejects unknown and ambiguous permission notices", () => {
    const permissionInfo = { permission: Permission.Keyboard, enabled: true };
    expect(() => inputAfterPermission(false, { permissionInfo, closeReason: "closed" })).toThrow("Invalid permission");
    expect(() => inputAfterPermission(false, { permissionInfo: { ...permissionInfo, permission: Permission.UNRECOGNIZED } })).toThrow("Unknown peer");
  });
});
