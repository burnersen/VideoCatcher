// VideoCatcher (https://github.com/burnersen/VideoCatcher)
// Copyright (C) 2026 burnersen (name and origin: NOTICE.md)
// SPDX-License-Identifier: AGPL-3.0-only
//
// The symbols of the page, as lines in a field of 24 by 24. A button in
// index.html names its symbol with data-icon, rows get theirs from icon().
"use strict";

const iconLines = {
  play: "M7 4.5v15l12-7.5z",
  pause: "M8 5v14M16 5v14",
  stop: "M6 6h12v12H6z",
  trash: "M4 7h16M9 7V4h6v3M6 7l1 13h10l1-13M10 11v5M14 11v5",
  tidy: "M4 6h10M4 12h7M4 18h7M14 16l3 3 5-6",
  gear: "M4 7h9M17 7h3M4 17h3M11 17h9M15 4.5v5M9 14.5v5",
  wrench: "M14.5 6.5a4 4 0 0 1 5-3l-2.6 2.6 1 2 2 1 2.6-2.6a4 4 0 0 1-5.5 4.5L8 20a2.1 2.1 0 0 1-3-3l9-9z",
  out: "M9 5H5v14h14v-4M13 4h7v7M20 4l-9 9",
  sort: "M7 5v14M3.5 15.5 7 19l3.5-3.5M17 19V5M13.5 8.5 17 5l3.5 3.5",
  menu: "M4 7h16M4 12h16M4 17h16",
  save: "M12 3v11M7.5 10 12 14.5 16.5 10M5 19.5h14",
  folder: "M3.5 6.5h6l2 2.5h9v10h-17z",
  retry: "M19.5 12a7.5 7.5 0 1 1-2.3-5.4L20 9M20 4v5h-5",
  dots: "M5 12h.01M12 12h.01M19 12h.01",
  clock: "M12 3.5a8.5 8.5 0 1 0 0 17 8.5 8.5 0 0 0 0-17zM12 7.5V12l3 2",
  check: "M5 12.5 10 17.5 19.5 7",
  warn: "M12 6v7M12 17.5h.01",
  info: "M12 3.5a8.5 8.5 0 1 0 0 17 8.5 8.5 0 0 0 0-17zM12 11v5M12 8h.01",
  ask: "M9 9.5a3 3 0 1 1 4.5 2.6c-1 .6-1.5 1.1-1.5 2.4M12 18h.01",
  user: "M12 4a4 4 0 1 0 0 8 4 4 0 0 0 0-8zM4.5 20c.8-4 3.8-5.5 7.5-5.5s6.7 1.5 7.5 5.5",
  key: "M8 11.5a4 4 0 1 0 0 8 4 4 0 0 0 0-8zM11 12.5 20 4M16.5 7.5l2.5 2.5",
  phone: "M8 3h8a1.5 1.5 0 0 1 1.5 1.5v15A1.5 1.5 0 0 1 16 21H8a1.5 1.5 0 0 1-1.5-1.5v-15A1.5 1.5 0 0 1 8 3zM11 18h2",
  right: "M9 5l7 7-7 7",
  left: "M15 5l-7 7 7 7",
  x: "M6 6l12 12M18 6 6 18",
  up: "M12 19V5M6 11l6-6 6 6",
  down: "M6 9l6 6 6-6",
  refresh: "M4 12a8 8 0 0 1 14-5l2 2M20 4v5h-5M20 12a8 8 0 0 1-14 5l-2-2M4 20v-5h5",
};

function icon(name) {
  return `<svg class="ic" viewBox="0 0 24 24" aria-hidden="true"><path d="${iconLines[name] || ""}"${name === "dots" ? ' stroke-width="3"' : ""}/></svg>`;
}

function placeIcons() {
  for (const node of document.querySelectorAll("[data-icon]")) node.insertAdjacentHTML("afterbegin", icon(node.dataset.icon));
}

globalThis.vcIcon = icon;
globalThis.vcPlaceIcons = placeIcons;
globalThis.vcIconLines = iconLines;
