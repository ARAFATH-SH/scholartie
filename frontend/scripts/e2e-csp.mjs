// Content-Security-Policy check (slice 29.3) in a real browser against the running servers:
// every page must carry the nonce policy and no page may report a policy violation, through
// the signed-out pages, the signed-in pages, an administrator's pages, the live editor (the
// sync server's WebSocket), a compile with the PDF viewer (the pdf.js worker), a figure upload
// (the presigned POST to storage) and a post with an image (a presigned image from storage).
//
//   make up && make migrate && make seed-dev
//   make api && make sync && make compile-worker      (in their own terminals)
//   cd frontend && npm run build && npm start          (or make web, which adds 'unsafe-eval')
//   cd frontend && npm run e2e:csp
//
// It signs in as test1@example.com and admin@example.com with DEV_SEED_PASSWORD (from the
// environment, or ../.env), makes a throwaway project and post and deletes them at the end,
// also when a check fails. Without a compile worker the PDF step is skipped and said so.
// E2E_BASE_URL (default http://localhost:3000) and E2E_BROWSER (chrome or firefox, browser.mjs)
// are optional. Exits 1 on the
// first failed check.

import assert from "node:assert/strict";
import { mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import path from "node:path";
import { fileURLToPath } from "node:url";

import { browserName, launchBrowser } from "./browser.mjs";
import { watchCsp } from "./csp-watch.mjs";

const frontendDir = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
const baseUrl = (process.env.E2E_BASE_URL ?? "http://localhost:3000").replace(/\/+$/, "");
// A small JPEG (backend test data) for the figure and the post image.
const photo = path.resolve(frontendDir, "../backend/internal/media/adapter/imaging/testdata/exif.jpg");

function seedPassword() {
  if (process.env.DEV_SEED_PASSWORD) return process.env.DEV_SEED_PASSWORD;
  try {
    const env = readFileSync(path.resolve(frontendDir, "../.env"), "utf8");
    const line = env.split("\n").find((l) => l.startsWith("DEV_SEED_PASSWORD="));
    return line?.slice("DEV_SEED_PASSWORD=".length).trim().replace(/^["']|["']$/g, "") || undefined;
  } catch {
    return undefined;
  }
}

function step(text) {
  console.log(`- ${text}`);
}

async function api(context, method, route, data) {
  const res = await context.request.fetch(`${baseUrl}/api/v1${route}`, { method, data });
  const body = res.status() === 204 ? null : await res.json().catch(() => null);
  return { status: res.status(), body };
}

// visit opens each path and waits until the network is quiet, so late scripts, images and
// sockets have run; then any violation they caused is in problems.
async function visit(page, paths, problems) {
  for (const p of paths) {
    const res = await page.goto(`${baseUrl}${p}`, { waitUntil: "networkidle", timeout: 30_000 }).catch((e) => {
      throw new Error(`${p}: ${e.message}`);
    });
    assert.ok(res && res.status() < 500, `${p}: HTTP ${res?.status()}`);
    await page.waitForTimeout(300);
    assert.deepEqual(problems, [], `Content-Security-Policy problems on ${p}`);
  }
  step(`no violation on ${paths.join(", ")}`);
}

async function main() {
  const password = seedPassword();
  assert.ok(password, "set DEV_SEED_PASSWORD (make seed-dev uses it), or put it in ../.env");
  const dir = mkdtempSync(path.join(tmpdir(), "e2e-csp-"));
  const stamp = Date.now().toString(36);
  const figure = path.join(dir, `csp-figure-${stamp}.jpg`);
  writeFileSync(figure, readFileSync(photo));

  const browser = await launchBrowser();
  console.log(`browser: ${browserName} ${browser.version()}`);
  const problems = [];
  let user;
  let projectId;
  let title;
  let postId;
  try {
    // Signed out.
    const visitor = await browser.newContext();
    await watchCsp(visitor, problems, "visitor");
    await visit(await visitor.newPage(), ["/", "/login", "/register", "/forgot-password"], problems);

    // A researcher.
    user = await browser.newContext();
    await watchCsp(user, problems, "test1");
    const login = await api(user, "POST", "/auth/login", { email: "test1@example.com", password });
    assert.equal(login.status, 200, `sign-in: HTTP ${login.status} (run make seed-dev)`);
    const me = await api(user, "GET", "/auth/me");
    const page = await user.newPage();
    await visit(
      page,
      [
        "/home",
        "/feed",
        "/search?q=graph",
        "/projects",
        "/projects/recommended",
        "/network",
        "/network/recommendations",
        "/notifications",
        "/messaging",
        "/events",
        "/profile",
        "/profile/edit",
        `/profile/${me.body.id}`,
        `/profile/${me.body.id}/posts`,
        "/settings/account",
      ],
      problems,
    );

    // A post with an image: the image is shown from storage through a presigned URL.
    const started = await api(user, "POST", "/posts/attachments/uploads", {
      kind: "image",
      name: path.basename(figure),
      size: readFileSync(figure).length,
    });
    if (started.status === 201) {
      const t = started.body;
      const form = Object.fromEntries(Object.entries(t.fields ?? {}));
      const up = await user.request.post(t.url, { multipart: { ...form, file: { name: path.basename(figure), mimeType: "image/jpeg", buffer: readFileSync(figure) } } });
      assert.ok(up.status() < 300, `storage POST: HTTP ${up.status()}`);
      const done = await api(user, "POST", `/posts/attachments/uploads/${t.uploadId ?? t.id}/complete`);
      if (done.status < 300) {
        const post = await api(user, "POST", "/posts", { body: `CSP check ${stamp}`, attachmentIds: [done.body.id] });
        if (post.status === 201) {
          postId = post.body.id;
          await visit(page, [`/posts/${postId}`], problems);
        }
      }
    }
    if (!postId) step("post with an image not checked (the upload API answered differently)");

    // A throwaway project: the workspace, the live editor and a figure upload.
    title = `CSP e2e ${stamp}`;
    const created = await api(user, "POST", "/projects", { title, description: "Throwaway project of npm run e2e:csp." });
    assert.equal(created.status, 201, `create project: HTTP ${created.status} ${JSON.stringify(created.body)}`);
    projectId = created.body.id;
    await visit(page, [`/projects/${projectId}`], problems);
    await page.goto(`${baseUrl}/projects/${projectId}/workspace`);
    const editor = page.getByRole("textbox", { name: "Editing main.tex" });
    await editor.waitFor({ timeout: 30_000 });
    // Connected to the sync server: Live, or Saved once the fresh document is stored.
    await page.getByRole("banner").getByRole("status").getByText(/^(Live|Saved)$/).waitFor({ timeout: 15_000 });
    await editor.click();
    await page.keyboard.press("Control+End");
    await page.keyboard.type(`\n% CSP check ${stamp}\n`);
    step("the live editor connected to the sync server and took typing");

    const input = page.getByLabel("Choose figures to upload");
    await input.setInputFiles([figure]);
    const uploads = page.getByRole("list", { name: "Uploads" });
    await uploads.getByText(/was uploaded/).waitFor({ timeout: 30_000 }).catch(async () => {
      throw new Error(`figure not uploaded. Uploads say: ${await uploads.innerText().catch(() => "(nothing)")}; ${problems.join("; ")}`);
    });
    step("a figure went to storage through the presigned POST");

    // A compile and the PDF viewer.
    await page.getByRole("button", { name: "Compile" }).click();
    const pdfPage = page.getByRole("region", { name: "PDF preview" }).locator("canvas").first();
    const shown = await pdfPage.waitFor({ timeout: 90_000 }).then(
      () => true,
      () => false,
    );
    if (shown) {
      await page.waitForTimeout(1000);
      step("the compiled PDF is drawn by the pdf.js worker");
    } else {
      const text = await page.getByRole("region", { name: "PDF preview" }).innerText().catch(() => "");
      step(`PDF viewer not checked: no PDF in 90 s (is make compile-worker running?) ${text.slice(0, 120).replace(/\s+/g, " ")}`);
    }
    assert.deepEqual(problems, [], "Content-Security-Policy problems in the workspace");

    // An administrator.
    const admin = await browser.newContext();
    await watchCsp(admin, problems, "admin");
    const adminLogin = await api(admin, "POST", "/auth/login", { email: "admin@example.com", password });
    assert.equal(adminLogin.status, 200, `admin sign-in: HTTP ${adminLogin.status}`);
    await visit(await admin.newPage(), ["/admin", `/admin/users/${me.body.id}`], problems);

    console.log("e2e Content-Security-Policy: all checks passed");
  } finally {
    if (user && projectId) {
      const del = await api(user, "DELETE", `/projects/${projectId}?confirm=${encodeURIComponent(title)}`).catch(() => null);
      console.log(del?.status === 204 ? `- deleted project ${projectId}` : `- could not delete project ${projectId} (HTTP ${del?.status})`);
    }
    if (user && postId) {
      const del = await api(user, "DELETE", `/posts/${postId}`).catch(() => null);
      console.log(del?.status === 204 ? `- deleted post ${postId}` : `- could not delete post ${postId} (HTTP ${del?.status})`);
    }
    await browser.close();
    rmSync(dir, { recursive: true, force: true });
  }
}

main().catch((err) => {
  console.error(`e2e Content-Security-Policy failed: ${err.message}`);
  process.exit(1);
});
