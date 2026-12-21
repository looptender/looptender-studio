import { readFileSync } from "node:fs";
import { join } from "node:path";

const testFonts = {
  wide: [["DejaVuSans.ttf", "100 599"], ["DejaVuSans-Bold.ttf", "600 900"]],
  condensed: [["DejaVuSansCondensed.ttf", "100 900"]],
};

export async function useFont(page, font) {
  const files = new Map(testFonts[font].map(([file]) => [file, readFileSync(join(import.meta.dirname, "..", "fonts", file))]));
  const faces = testFonts[font].map(([file, weight]) => `@font-face { font-family: "Manrope"; font-weight: ${weight}; src: url("/__test-font/${file}"); }`).join("\n");
  await page.route((url) => url.protocol === "http:" && url.hostname === "127.0.0.1", async (route) => {
    const request = route.request();
    const path = new URL(request.url()).pathname;
    if (path.startsWith("/__test-font/")) return route.fulfill({ body: files.get(path.slice("/__test-font/".length)), contentType: "font/ttf" });
    if (request.resourceType() === "document") {
      const response = await route.fetch();
      const headers = response.headers();
      headers["content-security-policy"] = `${headers["content-security-policy"]}; font-src 'self'`;
      return route.fulfill({ response, headers });
    }
    if (path.endsWith("/tokens.css")) {
      const response = await route.fetch();
      return route.fulfill({ response, body: `${await response.text()}\n${faces}\n` });
    }
    return route.fallback();
  });
}
