"use strict";

(() => {
  let boot = "";
  const source = new EventSource("/dev/events");
  source.addEventListener("ready", (event) => {
    if (boot && boot !== event.data) {
      location.reload();
      return;
    }
    boot = event.data;
  });
  source.addEventListener("reload", () => location.reload());
})();
