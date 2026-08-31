"use strict";

const fs = require("node:fs");

const { expect, test } = require("@playwright/test");

const fixturePath = process.env.BACKLOG_E2E_FIXTURE;
if (!fixturePath) {
  throw new Error("BACKLOG_E2E_FIXTURE is required; run npm run test:e2e");
}
const fixture = JSON.parse(fs.readFileSync(fixturePath, "utf8"));
const port = process.env.BACKLOG_E2E_PORT || "14783";
const baseURL = `http://127.0.0.1:${port}`;
const expectedOrigin = new URL(baseURL).origin;

function backlogLink(page, id) {
  return page.locator(`a[href="/backlogs/${id}"]`).first();
}

function backlogCard(page, id) {
  return page.locator(`article.backlog-card:has(a[href="/backlogs/${id}"])`).first();
}

async function assertReadOnly(page) {
  await expect(page.getByText("Read-only", { exact: true }).first()).toBeVisible();
  const forms = await page.locator("form").evaluateAll((elements) =>
    elements.map((element) => ({
      method: (element.getAttribute("method") || "get").toLowerCase(),
      action: new URL(element.getAttribute("action") || window.location.href, window.location.href).origin,
    })),
  );
  expect(forms.every((form) => form.method === "get" && form.action === expectedOrigin)).toBe(true);

  const operationControls = await page.locator("button, input[type=submit], a").evaluateAll((elements) =>
    elements
      .map((element) => (element.innerText || element.value || "").trim())
      .filter((label) => /^(?:create|assign|complete|delete|remove|update|cancel|start)(?:\s|$)/i.test(label)),
  );
  expect(operationControls).toEqual([]);
}

async function tabToHref(page, href) {
  await tabToLink(page, (activeHref) => activeHref === href);
}

async function tabToLink(page, predicate) {
  for (let attempt = 0; attempt < 24; attempt += 1) {
    await page.keyboard.press("Tab");
    const activeHref = await page.locator(":focus").getAttribute("href");
    if (predicate(activeHref)) {
      return activeHref;
    }
  }
  throw new Error("Tab sequence did not reach the requested link");
}

test.beforeEach(async ({ page }) => {
  const violations = [];
  page.on("request", (request) => {
    let requestOrigin;
    try {
      requestOrigin = new URL(request.url()).origin;
    } catch (error) {
      violations.push(`invalid request URL: ${error.message}`);
      return;
    }
    if (requestOrigin !== expectedOrigin || request.method() !== "GET") {
      violations.push(`${request.method()} ${request.url()}`);
    }
  });
  page.on("dialog", (dialog) => {
    violations.push(`dialog ${dialog.type()}`);
    void dialog.dismiss();
  });
  page.on("pageerror", (error) => {
    violations.push(`page error: ${error.message}`);
  });
  page.__e2eViolations = violations;
});

test.afterEach(async ({ page }) => {
  await page.waitForTimeout(0);
  expect(page.__e2eViolations).toEqual([]);
});

test("dashboard shows lifecycle states and switches views", async ({ page }) => {
  await page.goto("/");
  await expect(page).toHaveTitle("Dashboard - Agent Backlog");
  await expect(page.getByRole("heading", { name: "Backlog overview", level: 1 })).toBeVisible();
  for (const label of ["Open", "In Progress", "Done", "Cancelled"]) {
    await expect(page.getByRole("heading", { name: label, exact: true, level: 3 })).toBeVisible();
  }
  for (const id of [
    fixture.actionableBacklogId,
    fixture.blockedBacklogId,
    fixture.progressBacklogId,
    fixture.completedBacklogId,
    fixture.cancelledBacklogId,
  ]) {
    await expect(backlogLink(page, id)).toBeVisible();
  }
  await expect(backlogCard(page, fixture.actionableBacklogId).getByText("Actionable", { exact: true })).toBeVisible();
  await expect(backlogCard(page, fixture.blockedBacklogId).getByText("Blocked (1 dependencies)", { exact: true })).toBeVisible();

  await page.getByRole("link", { name: "List", exact: true }).click();
  await expect(page).toHaveURL(/[?&]view=list(?:&|$)/);
  await expect(page.getByRole("heading", { name: "List", exact: true, level: 2 })).toBeVisible();
  await expect(page.getByRole("table")).toBeVisible();
  const columnHeaders = await page.getByRole("columnheader").allTextContents();
  expect(columnHeaders).toEqual([
    "Backlog",
    "Epic",
    "State",
    "Assignee",
    "Updated",
  ]);
  await assertReadOnly(page);

  await page.getByRole("link", { name: "Timeline", exact: true }).click();
  await expect(page).toHaveURL(/[?&]view=timeline(?:&|$)/);
  await expect(page.getByRole("heading", { name: "Timeline", exact: true, level: 2 })).toBeVisible();
  const timelineModes = page.getByRole("navigation", { name: "Timeline event detail" });
  await expect(timelineModes.getByRole("link", { name: "Rich", exact: true })).toHaveAttribute("aria-current", "page");
  await expect(page.locator("#view-timeline .event-card").first()).toBeVisible();
  await expect(page.locator("#view-timeline .event-card pre code")).toHaveCount(0);

  await timelineModes.getByRole("link", { name: "JSON", exact: true }).click();
  await expect(page).toHaveURL(/event_view=json/);
  await expect(page.locator("#view-timeline .event-card pre code").first()).toContainText("\n  ");
  await timelineModes.getByRole("link", { name: "Rich", exact: true }).click();
  await expect(page).toHaveURL(/event_view=rich/);
  await expect(page.locator("#view-timeline .event-card pre code")).toHaveCount(0);
});

test("epics expose child links and page controls", async ({ page }) => {
  await page.goto("/epics");
  await expect(page.getByRole("heading", { name: "Epics", exact: true, level: 1 })).toBeVisible();
  const mainEpic = page.locator(`#epic-${fixture.mainEpicId}`);
  await expect(mainEpic).toBeVisible();
  await expect(mainEpic.getByRole("heading", { name: fixture.mainEpicTitle, level: 3 })).toBeVisible();
  await expect(mainEpic.getByRole("link", { name: "View all tasks", exact: true })).toBeVisible();
  await expect(backlogLink(mainEpic, fixture.actionableBacklogId)).toBeVisible();
  await expect(page.getByRole("heading", { name: fixture.emptyEpicTitle, level: 3 })).toBeVisible();
  await expect(page.locator(`#epic-${fixture.emptyEpicId}`).getByText("No linked tasks.", { exact: true })).toBeVisible();

  await page.getByRole("link", { name: "Next 12 epics", exact: true }).press("Enter");
  await expect(page).toHaveURL(/\/epics\?cursor=/);
  await expect(page.locator(`#epic-${fixture.mainEpicId}`)).toHaveCount(0);
  await expect(page.getByRole("link", { name: "First page", exact: true })).toBeVisible();
  await page.getByRole("link", { name: "First page", exact: true }).press("Enter");
  await expect(page.locator(`#epic-${fixture.mainEpicId}`)).toBeVisible();

  await page.locator(`#epic-${fixture.mainEpicId}`).getByRole("link", { name: "View all tasks", exact: true }).press("Enter");
  await expect(page).toHaveURL(new RegExp(`/\\?view=list&epic=${fixture.mainEpicId}$`));
  await expect(page.getByRole("heading", { name: "List", exact: true, level: 2 })).toBeVisible();
});

test("detail links show evidence and switch event formats", async ({ page }) => {
  await page.goto("/");
  await page.getByRole("link", { name: "List", exact: true }).click();
  await backlogLink(page, fixture.completedBacklogId).click();
  await expect(page).toHaveURL(new RegExp(`/backlogs/${fixture.completedBacklogId}$`));
  await expect(page.getByRole("heading", { level: 1 })).toContainText(`BL-${fixture.completedBacklogId}`);
  await expect(page.getByText("Start HEAD", { exact: true })).toBeVisible();
  await expect(page.getByText(fixture.startHead, { exact: true })).toBeVisible();
  await expect(page.getByText("Completion evidence recorded", { exact: true })).toBeVisible();
  await expect(page.getByText(fixture.completionCommit, { exact: true })).toBeVisible();

  const eventModes = page.getByRole("navigation", { name: "Event detail format" });
  await expect(eventModes.getByRole("link", { name: "Rich", exact: true })).toHaveAttribute("aria-current", "page");
  await eventModes.getByRole("link", { name: "JSON", exact: true }).click();
  await expect(page).toHaveURL(new RegExp(`/backlogs/${fixture.completedBacklogId}\\?event_view=json$`));
  const eventJSON = (await page.locator(".detail-events .event-card pre code").allTextContents()).join("\n");
  expect(eventJSON).toContain(`"start_head": "${fixture.startHead}"`);
  expect(eventJSON).toContain(`"commit": "${fixture.completionCommit}"`);

  await eventModes.getByRole("link", { name: "Rich", exact: true }).click();
  await expect(page).toHaveURL(new RegExp(`/backlogs/${fixture.completedBacklogId}\\?event_view=rich$`));
  await expect(page.locator(".detail-events .event-card pre code")).toHaveCount(0);
  await expect(page.getByText("Start HEAD", { exact: true })).toBeVisible();
});

test("escaped title and comment remain text and controls stay read-only", async ({ page }) => {
  await page.goto("/");
  await page.getByRole("link", { name: "List", exact: true }).click();
  await backlogLink(page, fixture.escapedBacklogId).click();
  await expect(page).toHaveURL(new RegExp(`/backlogs/${fixture.escapedBacklogId}$`));
  await expect(page.getByRole("heading", { level: 1 })).toContainText(fixture.htmlTitle);
  const mainText = await page.locator("#main-content").innerText();
  expect(mainText).toContain('<script>alert("comment")</script>');
  expect(mainText).toContain("plain text");

  const scripts = await page.locator("script").evaluateAll((elements) =>
    elements.map((element) => ({ src: element.getAttribute("src"), text: element.textContent.trim() })),
  );
  expect(scripts).toEqual([{ src: "/static/app.js", text: "" }]);
  await assertReadOnly(page);
});

test("representative navigation works with Tab and Enter", async ({ page }) => {
  await page.goto("/");
  await tabToHref(page, "#main-content");
  await page.keyboard.press("Enter");
  await expect(page).toHaveURL(/#main-content$/);
  await tabToHref(page, "/epics");
  await page.keyboard.press("Enter");
  await expect(page).toHaveURL(/\/epics$/);
  await expect(page.getByRole("heading", { name: "Epics", exact: true, level: 1 })).toBeVisible();

  await tabToHref(page, "/");
  await page.keyboard.press("Enter");
  await expect(page).toHaveURL(/\/$/);
  await tabToLink(page, (activeHref) => {
    if (!activeHref) {
      return false;
    }
    const linkURL = new URL(activeHref, baseURL);
    return linkURL.pathname === "/" && linkURL.searchParams.get("view") === "list";
  });
  await page.keyboard.press("Enter");
  await expect(page).toHaveURL(/[?&]view=list/);
  await tabToHref(page, `/backlogs/${fixture.actionableBacklogId}`);
  await page.keyboard.press("Enter");
  await expect(page).toHaveURL(new RegExp(`/backlogs/${fixture.actionableBacklogId}$`));
});
