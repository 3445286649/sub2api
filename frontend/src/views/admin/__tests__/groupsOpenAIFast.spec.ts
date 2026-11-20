import { describe, expect, it } from "vitest";

import {
  normalizeGroupOpenAIFast,
  supportsGroupOpenAIFast,
} from "../groupsOpenAIFast";
import en from "@/i18n/locales/en/admin/overview";
import zh from "@/i18n/locales/zh/admin/overview";

describe("groupsOpenAIFast", () => {
  it("supports OpenAI and composite groups", () => {
    expect(supportsGroupOpenAIFast("openai")).toBe(true);
    expect(supportsGroupOpenAIFast("composite")).toBe(true);
    expect(supportsGroupOpenAIFast("anthropic")).toBe(false);
  });

  it("clears stale enabled state on unsupported platforms", () => {
    expect(normalizeGroupOpenAIFast("openai", true)).toBe(true);
    expect(normalizeGroupOpenAIFast("composite", true)).toBe(true);
    expect(normalizeGroupOpenAIFast("anthropic", true)).toBe(false);
    expect(normalizeGroupOpenAIFast("openai", false)).toBe(false);
  });

  it("provides localized Ultra Fast switch labels naming the supported models", () => {
    for (const locale of [zh, en]) {
      expect(locale.groups.openaiFast).toMatchObject({
        ultrafast: expect.stringContaining("Ultrafast"),
        ultrafastHint: expect.stringContaining("GPT-6.2 Sol / Astra"),
      });
      expect(locale.groups.openaiFast.ultrafastHint).toContain("GPT-6 Astra");
      expect(locale.groups.openaiFast.ultrafastHint).toContain("GPT-6.1 Sol");
    }
    expect(zh.groups.openaiFast.ultrafastHint).toContain("留空固定 6 倍");
    expect(en.groups.openaiFast.ultrafastHint).toContain("a fixed 6x Standard rate");
  });

  it("provides localized switch labels", () => {
    expect(zh.groups.openaiFast).toMatchObject({
      title: expect.any(String),
      force: expect.any(String),
      hint: expect.stringContaining("上游返回不改变指定计费档位"),
      free: expect.any(String),
      freeHint: expect.stringContaining("Standard"),
      standard: "标准档（Standard）",
      modelsHint: expect.stringContaining("始终按标准档请求和计费"),
    });
    expect(en.groups.openaiFast).toMatchObject({
      title: expect.any(String),
      force: expect.any(String),
      hint: expect.stringContaining("Upstream tier reports do not change the configured billing tier"),
      free: expect.any(String),
      freeHint: expect.stringContaining("Standard"),
      standard: "Standard",
      modelsHint: expect.stringContaining("always use Standard requests and billing"),
    });
  });
});
