(function () {
  "use strict";

  var main = document.querySelector("[data-api-refresh]");
  if (!main) {
    return;
  }

  var status = main.querySelector("[data-client-status]");
  var reloadButton = main.querySelector("[data-reload]");
  var timer = null;
  var requestNumber = 0;
  var activeController = null;

  function setStatus(message) {
    if (status) {
      status.textContent = message;
    }
  }

  function refreshFromAPI() {
    if (activeController) {
      activeController.abort();
    }
    var requestID = requestNumber + 1;
    requestNumber = requestID;
    var controller = new AbortController();
    activeController = controller;
    var timeout = window.setTimeout(function () {
      controller.abort();
    }, 10000);

    return fetch(main.getAttribute("data-api-refresh"), {
      method: "GET",
      headers: { Accept: "application/json" },
      signal: controller.signal,
      credentials: "same-origin"
    }).then(function (response) {
      if (!response.ok) {
        throw new Error("refresh failed");
      }
      var contentType = response.headers.get("content-type") || "";
      if (contentType.toLowerCase().indexOf("application/json") !== 0) {
        throw new Error("unexpected response type");
      }
      return response.json();
    }).then(function (payload) {
      if (requestID !== requestNumber) {
        return;
      }
      var count = Array.isArray(payload.items) ? payload.items.length : 0;
      var now = new Date();
      setStatus("Read-only API checked at " + now.toLocaleTimeString() + " (" + count + " item preview).");
    }).catch(function (error) {
      if (requestID !== requestNumber || error.name === "AbortError") {
        return;
      }
      setStatus("The read-only API could not be checked. Use Reload to try again.");
    }).finally(function () {
      window.clearTimeout(timeout);
      if (activeController === controller) {
        activeController = null;
      }
    });
  }

  function stopPolling() {
    if (timer !== null) {
      window.clearTimeout(timer);
      timer = null;
    }
  }

  function schedulePolling() {
    stopPolling();
    if (document.visibilityState !== "visible") {
      return;
    }
    timer = window.setTimeout(function () {
      refreshFromAPI().finally(schedulePolling);
    }, 10000);
  }

  if (reloadButton) {
    reloadButton.addEventListener("click", function () {
      refreshFromAPI().finally(function () {
        window.location.reload();
      });
    });
  }

  document.addEventListener("visibilitychange", function () {
    if (document.visibilityState !== "visible") {
      stopPolling();
      return;
    }
    refreshFromAPI().finally(schedulePolling);
  });

  refreshFromAPI().finally(schedulePolling);
}());
