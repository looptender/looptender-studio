import base from "./playwright.config.mjs";

export default { ...base, testDir: "real-core", projects: base.projects.filter((p) => p.name === "desktop") };
