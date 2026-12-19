import { describe, expect, it } from "vitest";
import {
  appHref,
  assetHref,
  googleMapsEmbedUrl,
  hostOf,
  isBinaryText,
  isHtmlHref,
  isImageHref,
  isMermaidHref,
  isPdfHref,
  noteCandidateFromHref,
  safeFrameUrl,
  textAssetLang,
  tweetIdFromUrl,
  webHref,
  youtubeEmbedUrl,
  youtubeStartSeconds,
} from "./urls";

describe("appHref", () => {
  it("maps root and vault-relative app links to live top-level launch URLs", () => {
    expect(appHref("/apps/weekly/", { vault: "work", staticMode: false })).toBe(
      "/apps/weekly/?__track_vault=work",
    );
    expect(appHref("apps/weekly?tab=2#summary", { vault: "work", staticMode: false })).toBe(
      "/apps/weekly/?tab=2&__track_vault=work#summary",
    );
    expect(appHref("./apps/weekly/?vault=app-value", { staticMode: false })).toBe(
      "/apps/weekly/?vault=app-value",
    );
  });

  it("anchors static links to the site subpath or external apps base", () => {
    expect(appHref("apps/weekly/?q=a%2Fb#result", { staticMode: true, baseURL: "/manual/" })).toBe(
      "/manual/apps/weekly/?q=a%2Fb#result",
    );
    expect(
      appHref("/apps/weekly/", {
        staticMode: true,
        baseURL: "/manual/",
        appsBaseURL: "https://tools.example/base/",
      }),
    ).toBe("https://tools.example/base/apps/weekly/");
  });

  it("does not reinterpret non-app links or paths with traversal", () => {
    expect(appHref("../apps/weekly/", { staticMode: false })).toBeNull();
    expect(appHref("apps/../secret/", { staticMode: false })).toBeNull();
    expect(appHref("apps/weekly/%2e%2e/secret", { staticMode: false })).toBeNull();
    expect(appHref("apps/weekly/file%2fother.js", { staticMode: false })).toBeNull();
    expect(appHref("https://example.com/apps/weekly/", { staticMode: false })).toBeNull();
  });
});

describe("webHref", () => {
  it("upgrades bare domains to https", () => {
    expect(webHref("www.example.com")).toBe("https://www.example.com");
    expect(webHref("example.com/path")).toBe("https://example.com/path");
  });
  it("leaves URLs with a scheme and non-domain text untouched", () => {
    expect(webHref("https://x.com")).toBe("https://x.com");
    expect(webHref("mailto:a@b.com")).toBe("mailto:a@b.com");
    expect(webHref("/local/path")).toBe("/local/path");
  });
});

describe("noteCandidateFromHref", () => {
  it("returns the note title, stripping .md / query / hash", () => {
    expect(noteCandidateFromHref("Some Note")).toBe("Some Note");
    expect(noteCandidateFromHref("Some Note.md")).toBe("Some Note");
    expect(noteCandidateFromHref("note?x=1#h")).toBe("note");
  });
  it("decodes percent-encoding", () => {
    expect(noteCandidateFromHref("Caf%C3%A9")).toBe("Café");
  });
  it("returns empty for anchors and explicit schemes", () => {
    expect(noteCandidateFromHref("#anchor")).toBe("");
    expect(noteCandidateFromHref("http://x")).toBe("");
  });
});

describe("assetHref", () => {
  it("maps an assets/ reference to the per-kind asset endpoint", () => {
    expect(assetHref("../assets/a.png", "note", "docs")).toBe("/api/asset?kind=note&name=a.png&vault=docs");
    expect(assetHref("../../assets/a.png", "note")).toBeNull();
    expect(assetHref("assets/a.png", "note")).toBe("/api/asset?kind=note&name=a.png");
    expect(assetHref("./assets/a.png", "journal")).toBe("/api/asset?kind=journal&name=a.png");
  });
  it("returns null for non-asset references", () => {
    expect(assetHref("http://x/assets/a", "note")).toBeNull();
    expect(assetHref("other/a.png", "note")).toBeNull();
    expect(assetHref("assets/", "note")).toBeNull();
  });
});

describe("youtubeEmbedUrl", () => {
  it("builds privacy-enhanced embed URLs", () => {
    expect(youtubeEmbedUrl("https://youtu.be/abcdef")).toBe(
      "https://www.youtube-nocookie.com/embed/abcdef",
    );
    expect(youtubeEmbedUrl("https://www.youtube.com/watch?v=abcdefg")).toBe(
      "https://www.youtube-nocookie.com/embed/abcdefg",
    );
  });
  it("carries a start time", () => {
    expect(youtubeEmbedUrl("https://youtube.com/watch?v=abcdefg&t=90")).toBe(
      "https://www.youtube-nocookie.com/embed/abcdefg?start=90",
    );
  });
  it("returns null for non-YouTube and unparseable URLs", () => {
    expect(youtubeEmbedUrl("https://example.com")).toBeNull();
    expect(youtubeEmbedUrl("not a url ???")).toBeNull();
  });
});

describe("googleMapsEmbedUrl", () => {
  it("passes an existing /maps/embed URL through unchanged", () => {
    expect(googleMapsEmbedUrl("https://www.google.com/maps/embed?pb=!1m18")).toBe(
      "https://www.google.com/maps/embed?pb=!1m18",
    );
  });
  it("builds a keyless embed from a ?q= query, carrying zoom", () => {
    expect(googleMapsEmbedUrl("https://maps.google.com/maps?q=35.6896,139.6917&z=16&output=embed")).toBe(
      "https://maps.google.com/maps?q=35.6896%2C139.6917&z=16&output=embed",
    );
  });
  it("derives q/z from an @lat,lng,zoom share path", () => {
    expect(googleMapsEmbedUrl("https://www.google.com/maps/@35.6896,139.6917,16z")).toBe(
      "https://maps.google.com/maps?q=35.6896%2C139.6917&z=16&output=embed",
    );
  });
  it("returns null for non-maps URLs and unresolvable short links", () => {
    expect(googleMapsEmbedUrl("https://example.com")).toBeNull();
    expect(googleMapsEmbedUrl("https://maps.app.goo.gl/abcdef")).toBeNull();
  });
});

describe("youtubeStartSeconds", () => {
  it("parses plain seconds and the 1h2m3s form", () => {
    expect(youtubeStartSeconds(null)).toBe(0);
    expect(youtubeStartSeconds("90")).toBe(90);
    expect(youtubeStartSeconds("1h2m3s")).toBe(3723);
    expect(youtubeStartSeconds("2m")).toBe(120);
    expect(youtubeStartSeconds("abc")).toBe(0);
  });
});

describe("tweetIdFromUrl", () => {
  it("extracts the status id from twitter.com / x.com", () => {
    expect(tweetIdFromUrl("https://twitter.com/u/status/123")).toBe("123");
    expect(tweetIdFromUrl("https://x.com/u/status/456")).toBe("456");
  });
  it("returns null for other hosts", () => {
    expect(tweetIdFromUrl("https://example.com")).toBeNull();
  });
});

describe("href type guards", () => {
  it("recognizes images and pdfs ignoring query/hash and case", () => {
    expect(isImageHref("a.png")).toBe(true);
    expect(isImageHref("a.JPG")).toBe(true);
    expect(isImageHref("a.png?x=1")).toBe(true);
    expect(isImageHref("a.txt")).toBe(false);
    expect(isPdfHref("a.pdf")).toBe(true);
    expect(isPdfHref("a.PDF?x")).toBe(true);
    expect(isPdfHref("a.txt")).toBe(false);
  });
});

describe("text-file asset embeds", () => {
  it("recognizes mermaid sources by extension", () => {
    expect(isMermaidHref("assets/chart.mmd")).toBe(true);
    expect(isMermaidHref("assets/CHART.MERMAID?x=1")).toBe(true);
    expect(isMermaidHref("assets/chart.txt")).toBe(false);
  });
  it("maps every extension to a render language — aliases translated, the rest passed through", () => {
    expect(textAssetLang("assets/chart.mmd")).toBe("mermaid");
    expect(textAssetLang("assets/flow.d2")).toBe("d2");
    expect(textAssetLang("assets/architecture.c4")).toBe("likec4");
    expect(textAssetLang("assets/architecture.likec4")).toBe("likec4");
    expect(textAssetLang("assets/ARCHITECTURE.C4?version=2")).toBe("likec4");
    expect(textAssetLang("assets/notes.txt")).toBe("");
    expect(textAssetLang("assets/data.json")).toBe("json");
    expect(textAssetLang("assets/run.sh")).toBe("bash");
    // No whitelist: an unmapped extension is its own language, no extension is plain text.
    expect(textAssetLang("assets/main.go")).toBe("go");
    expect(textAssetLang("assets/Makefile")).toBe("");
    // draw.io sources ride the same rule; the embed renders them as diagrams, not code.
    expect(textAssetLang("assets/flow.drawio")).toBe("drawio");
  });
  it("matches .html/.htm as HTML documents", () => {
    expect(isHtmlHref("assets/demo.html")).toBe(true);
    expect(isHtmlHref("assets/page.htm")).toBe(true);
    expect(isHtmlHref("https://example.com/app.HTML?v=1")).toBe(true);
    expect(isHtmlHref("assets/photo.png")).toBe(false);
    expect(isHtmlHref("assets/notes.txt")).toBe(false);
    expect(isHtmlHref("assets/htmlnotes.md")).toBe(false);
  });
  it("sniffs binary content so a binary attachment degrades to a link", () => {
    expect(isBinaryText("plain text\nwith lines\tand tabs\n")).toBe(false);
    expect(isBinaryText("PK\u0003\u0004zip header")).toBe(true);
    expect(isBinaryText("\u0000")).toBe(true);
  });
});

describe("safeFrameUrl", () => {
  it("allows http(s) and relative paths, rejects dangerous schemes", () => {
    expect(safeFrameUrl("https://x")).toBe("https://x");
    expect(safeFrameUrl("/rel")).toBe("/rel");
    expect(safeFrameUrl("./rel")).toBe("./rel");
    expect(safeFrameUrl("javascript:alert(1)")).toBeNull();
    expect(safeFrameUrl("data:text/html,x")).toBeNull();
  });
});

describe("hostOf", () => {
  it("returns the hostname, or the input when unparseable", () => {
    expect(hostOf("https://a.b.com/x")).toBe("a.b.com");
    expect(hostOf("garbage")).toBe("garbage");
  });
});
