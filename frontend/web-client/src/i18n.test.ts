import { describe, expect, it } from "vitest";

import { configureLocale, localeOptions, t } from "./i18n";

describe("WebClient connection status translations", () => {
	it("uses the same human-first language order and Chinese names as the admin console", () => {
		expect(localeOptions).toEqual([
			{ value: "zh-CN", label: "简体中文" }, { value: "zh-TW", label: "繁體中文" }, { value: "en", label: "English" },
			{ value: "ja", label: "日本語" }, { value: "ko", label: "한국어" }, { value: "fr", label: "Français" },
			{ value: "es", label: "Español" }, { value: "ru", label: "Русский" },
		]);
	});
  it("keeps deployment identifiers out of the compact readiness label", () => {
    for (const { value } of localeOptions) {
      configureLocale(value);
      for (const state of ["ready", "grantReady"] as const) {
        expect(t(state, { generation: 12345678 })).not.toMatch(/12345678|\{generation\}/);
      }
    }
    configureLocale("zh-CN");
  });
  it("localizes every connection phase in Simplified Chinese", () => {
    configureLocale("zh-CN");
    expect([
      t("stateRendezvous"),
      t("stateRelay"),
      t("stateHandshake"),
      t("stateAuthenticating"),
      t("stateConnected"),
    ]).toEqual([
      "正在查找设备…",
      "正在连接中继节点…",
      "正在验证远程设备…",
      "正在验证远程密码…",
      "已连接",
    ]);
  });

  it("provides Japanese connection-state copy", () => {
    configureLocale("ja");
    expect(t("stateConnected")).toBe("接続済み");
    expect(t("stateAuthenticating")).toBe("接続先のパスワードを確認しています…");
  });
});
