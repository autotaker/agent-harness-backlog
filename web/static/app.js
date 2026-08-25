"use strict";

const LOCAL_TIME_OPTIONS = Object.freeze({
  year: "numeric",
  month: "short",
  day: "numeric",
  hour: "2-digit",
  minute: "2-digit",
  second: "2-digit",
  timeZoneName: "short"
});

const LOCAL_DATE_OPTIONS = Object.freeze({
  year: "numeric",
  month: "long",
  day: "numeric"
});

let localTimeFormatter;
let localDateFormatter;

function getLocalTimeFormatter() {
  if (localTimeFormatter !== undefined) {
    return localTimeFormatter;
  }
  if (typeof Intl === "undefined" || typeof Intl.DateTimeFormat !== "function") {
    localTimeFormatter = null;
    return localTimeFormatter;
  }
  try {
    localTimeFormatter = new Intl.DateTimeFormat(undefined, LOCAL_TIME_OPTIONS);
  } catch (_error) {
    localTimeFormatter = null;
  }
  return localTimeFormatter;
}

function getLocalDateFormatter() {
  if (localDateFormatter !== undefined) {
    return localDateFormatter;
  }
  if (typeof Intl === "undefined" || typeof Intl.DateTimeFormat !== "function") {
    localDateFormatter = null;
    return localDateFormatter;
  }
  try {
    localDateFormatter = new Intl.DateTimeFormat(undefined, LOCAL_DATE_OPTIONS);
  } catch (_error) {
    localDateFormatter = null;
  }
  return localDateFormatter;
}

function parseDateTime(timeElement) {
  const value = timeElement.getAttribute("datetime") || "";
  if (value === "") {
    return null;
  }
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) {
    return null;
  }
  return date;
}

function formatLocalTimes() {
  const formatter = getLocalTimeFormatter();
  const timeElements = document.querySelectorAll("time[data-local-time]");
  for (const timeElement of timeElements) {
    const date = parseDateTime(timeElement);
    if (!date || !formatter) {
      if (!date) {
        timeElement.textContent = "Unknown time";
      }
      continue;
    }
    timeElement.textContent = formatter.format(date);
  }
}

function updateTimeZoneLabels() {
  const labels = document.querySelectorAll("[data-time-zone]");
  const formatter = getLocalTimeFormatter();
  let timeZone = "Browser local time";
  if (!formatter) {
    timeZone = "UTC (JavaScript unavailable)";
  } else {
    try {
      const resolved = formatter.resolvedOptions();
      if (resolved.timeZone) {
        timeZone = resolved.timeZone;
      }
    } catch (_error) {
      timeZone = "Browser local time";
    }
  }
  for (const labelElement of labels) {
    labelElement.textContent = timeZone;
  }
}

function localDateParts(date) {
  const formatter = getLocalDateFormatter();
  if (!formatter) {
    return null;
  }
  try {
    const parts = formatter.formatToParts(date);
    const values = new Map();
    for (const part of parts) {
      if (part.type === "year" || part.type === "month" || part.type === "day") {
        values.set(part.type, part.value);
      }
    }
    if (!values.has("year") || !values.has("month") || !values.has("day")) {
      return null;
    }
    return {
      key: `${values.get("year")}-${values.get("month")}-${values.get("day")}`,
      label: formatter.format(date)
    };
  } catch (_error) {
    return null;
  }
}

function regroupTimeline() {
  const timelineElement = document.querySelector("[data-local-timeline]");
  const dateFormatter = getLocalDateFormatter();
  if (!timelineElement || !dateFormatter) {
    return;
  }

  const eventElements = Array.from(timelineElement.querySelectorAll("[data-timeline-event]"));
  if (eventElements.length === 0) {
    return;
  }

  const groupedEvents = new Map();
  for (const eventElement of eventElements) {
    const timeElement = eventElement.querySelector("time[data-local-time]");
    const date = timeElement ? parseDateTime(timeElement) : null;
    const localDate = date ? localDateParts(date) : null;
    const key = localDate ? localDate.key : "unknown";
    const label = localDate ? localDate.label : "Unknown date";
    if (!groupedEvents.has(key)) {
      groupedEvents.set(key, { label, events: [] });
    }
    groupedEvents.get(key).events.push(eventElement);
  }

  while (timelineElement.firstChild) {
    timelineElement.removeChild(timelineElement.firstChild);
  }

  for (const group of groupedEvents.values()) {
    const groupElement = document.createElement("li");
    groupElement.className = "timeline-group";
    groupElement.setAttribute("data-timeline-group", "");

    const headingElement = document.createElement("h3");
    headingElement.setAttribute("data-timeline-date", "");
    headingElement.textContent = group.label;
    groupElement.append(headingElement);

    const eventsElement = document.createElement("ol");
    eventsElement.className = "timeline-events";
    for (const eventElement of group.events) {
      eventsElement.append(eventElement);
    }
    groupElement.append(eventsElement);
    timelineElement.append(groupElement);
  }
}

function appendJSONToken(fragment, className, value) {
  const tokenElement = document.createElement("span");
  tokenElement.className = className;
  tokenElement.append(document.createTextNode(value));
  fragment.append(tokenElement);
}

function appendJSONText(fragment, value) {
  fragment.append(document.createTextNode(value));
}

function highlightJSONCode(codeElement) {
  const source = codeElement.textContent || "";
  if (source.trim() === "") {
    return;
  }
  try {
    JSON.parse(source);
  } catch (_error) {
    return;
  }

  const fragment = document.createDocumentFragment();
  let index = 0;
  while (index < source.length) {
    const character = source[index];
    if (/\s/.test(character)) {
      const start = index;
      while (index < source.length && /\s/.test(source[index])) {
        index += 1;
      }
      appendJSONText(fragment, source.slice(start, index));
      continue;
    }

    if (character === '"') {
      const start = index;
      index += 1;
      while (index < source.length) {
        if (source[index] === "\\") {
          index += 2;
          continue;
        }
        if (source[index] === '"') {
          index += 1;
          break;
        }
        index += 1;
      }
      let lookahead = index;
      while (lookahead < source.length && /\s/.test(source[lookahead])) {
        lookahead += 1;
      }
      const className = source[lookahead] === ":" ? "json-key" : "json-string";
      appendJSONToken(fragment, className, source.slice(start, index));
      continue;
    }

    if ("{}[],:".includes(character)) {
      appendJSONToken(fragment, "json-punctuation", character);
      index += 1;
      continue;
    }

    const numberMatch = source.slice(index).match(/^-?(?:0|[1-9]\d*)(?:\.\d+)?(?:[eE][+-]?\d+)?/);
    if (numberMatch) {
      appendJSONToken(fragment, "json-number", numberMatch[0]);
      index += numberMatch[0].length;
      continue;
    }

    const literalMatch = source.slice(index).match(/^(true|false|null)/);
    if (literalMatch) {
      const className = literalMatch[0] === "null" ? "json-null" : "json-boolean";
      appendJSONToken(fragment, className, literalMatch[0]);
      index += literalMatch[0].length;
      continue;
    }

    appendJSONText(fragment, character);
    index += 1;
  }

  codeElement.textContent = "";
  codeElement.append(fragment);
}

function highlightJSONPayloads() {
  const codeElements = document.querySelectorAll("[data-json-code]");
  for (const codeElement of codeElements) {
    highlightJSONCode(codeElement);
  }
}

function setClientStatus(statusElement, message) {
  if (statusElement) {
    statusElement.textContent = message;
  }
}

function readSameOriginAPIPath(mainElement) {
  const value = mainElement.getAttribute("data-api-refresh") || "";
  if (value === "") {
    return null;
  }
  try {
    const apiURL = new URL(value, window.location.origin);
    if (apiURL.origin !== window.location.origin || !apiURL.pathname.startsWith("/api/")) {
      return null;
    }
    return `${apiURL.pathname}${apiURL.search}`;
  } catch (_error) {
    return null;
  }
}

function initializeReadOnlyRefresh(mainElement) {
  const statusElement = mainElement.querySelector("[data-client-status]");
  const reloadButton = mainElement.querySelector("[data-reload]");
  const apiPath = readSameOriginAPIPath(mainElement);
  let timer = null;
  let requestNumber = 0;
  let activeController = null;

  function stopPolling() {
    if (timer !== null) {
      window.clearTimeout(timer);
      timer = null;
    }
  }

  async function refreshFromAPI() {
    if (!apiPath) {
      return;
    }
    if (activeController) {
      activeController.abort();
    }
    const requestID = requestNumber + 1;
    requestNumber = requestID;
    const controller = new AbortController();
    activeController = controller;
    const timeout = window.setTimeout(() => controller.abort(), 10000);
    try {
      const response = await fetch(apiPath, {
        method: "GET",
        headers: { Accept: "application/json" },
        signal: controller.signal,
        credentials: "same-origin"
      });
      if (!response.ok) {
        throw new Error("refresh failed");
      }
      const contentType = response.headers.get("content-type") || "";
      if (!contentType.toLowerCase().startsWith("application/json")) {
        throw new Error("unexpected response type");
      }
      const payload = await response.json();
      if (requestID !== requestNumber) {
        return;
      }
      const count = Array.isArray(payload.items) ? payload.items.length : 0;
      const refreshedAt = new Date();
      const formatter = getLocalTimeFormatter();
      const refreshedLabel = formatter && !Number.isNaN(refreshedAt.getTime()) ? formatter.format(refreshedAt) : "UTC";
      setClientStatus(statusElement, `Read-only API checked at ${refreshedLabel} (${count} item preview).`);
    } catch (error) {
      if (requestID !== requestNumber || error.name === "AbortError") {
        return;
      }
      setClientStatus(statusElement, "The read-only API could not be checked. Use Reload to try again.");
    } finally {
      window.clearTimeout(timeout);
      if (activeController === controller) {
        activeController = null;
      }
    }
  }

  function schedulePolling() {
    stopPolling();
    if (!apiPath || document.visibilityState !== "visible") {
      return;
    }
    timer = window.setTimeout(async () => {
      await refreshFromAPI();
      schedulePolling();
    }, 10000);
  }

  if (reloadButton) {
    reloadButton.addEventListener("click", async () => {
      await refreshFromAPI();
      window.location.reload();
    });
  }

  document.addEventListener("visibilitychange", () => {
    if (document.visibilityState !== "visible") {
      stopPolling();
      return;
    }
    void refreshFromAPI().finally(schedulePolling);
  });

  void refreshFromAPI().finally(schedulePolling);
}

function initialize() {
  updateTimeZoneLabels();
  formatLocalTimes();
  regroupTimeline();
  highlightJSONPayloads();

  const mainElement = document.querySelector("main[data-api-refresh]");
  if (mainElement) {
    initializeReadOnlyRefresh(mainElement);
  }
}

initialize();
