// Content-Security-Policy checks shared by the browser scripts (slice 29.3): every page of a
// context reports each policy violation, and each document the browser loads must carry the
// page policy with a nonce.

// watchCsp records into problems every securitypolicyviolation and every console message
// about the policy, from every page of context, and every page document without a policy.
export async function watchCsp(context, problems, who = "") {
  const prefix = who ? `${who}: ` : "";
  await context.addInitScript(() => {
    document.addEventListener("securitypolicyviolation", (e) => {
      console.error(`CSP violation: ${e.effectiveDirective} blocked ${e.blockedURI || "(inline)"} at ${e.sourceFile || "?"}:${e.lineNumber}`);
    });
  });
  const watchPage = (page) => {
    page.on("console", (m) => {
      const text = m.text();
      if (/Content Security Policy|CSP violation/i.test(text)) problems.push(`${prefix}${text}`);
    });
    page.on("response", (res) => {
      const req = res.request();
      if (req.resourceType() !== "document" || !res.url().startsWith(new URL(page.url() || res.url()).origin)) return;
      if (new URL(res.url()).pathname.startsWith("/api/")) return;
      const policy = res.headers()["content-security-policy"] ?? "";
      if (!/script-src [^;]*'nonce-[^']+'/.test(policy) || /script-src [^;]*'unsafe-inline'/.test(policy)) {
        problems.push(`${prefix}${res.url()} has no nonce policy: ${policy || "(none)"}`);
      }
      if (!/frame-ancestors 'none'/.test(policy)) problems.push(`${prefix}${res.url()} may be framed: ${policy}`);
    });
  };
  context.pages().forEach(watchPage);
  context.on("page", watchPage);
}
