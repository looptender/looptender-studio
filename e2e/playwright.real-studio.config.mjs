import base from "./playwright.config.mjs";

export default {
  ...base,
  testDir: "real-studio",
  outputDir: "test-results/real-studio",
  webServer: undefined,
  use: { ...base.use, baseURL: process.env.CORE_URL },
};
