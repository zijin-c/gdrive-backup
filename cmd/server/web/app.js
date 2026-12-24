/* GBackup panel — vanilla JS, no build step, no CDN. Apple-inspired UI. */
(() => {
'use strict';

// ================= utils =================
const $ = (s, el = document) => el.querySelector(s);
const $$ = (s, el = document) => [...el.querySelectorAll(s)];
const esc = (v) => String(v ?? '').replace(/[&<>"']/g, c => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[c]));
const jsArg = (v) => esc(JSON.stringify(String(v ?? '')));

// Icons: Custom 24x24 SF-Symbols-inspired vector set (outline + filled/duotone).
let _gid = 0;
const I = {
  home: '<path d="M3.5 10.6 12 3.8l8.5 6.8"/><path d="M5.5 9.2V19a1.8 1.8 0 0 0 1.8 1.8h9.4a1.8 1.8 0 0 0 1.8-1.8V9.2"/><path d="M9.75 20.8v-5.6a1.5 1.5 0 0 1 1.5-1.5h1.5a1.5 1.5 0 0 1 1.5 1.5v5.6"/>',
  cloud: '<path d="M6.8 19h10.8a4.4 4.4 0 0 0 .7-8.75 5.8 5.8 0 0 0-11.2-1.5A4.6 4.6 0 0 0 6.8 19Z"/>',
  server: '<rect x="3.5" y="4" width="17" height="6.5" rx="2.2"/><rect x="3.5" y="13.5" width="17" height="6.5" rx="2.2"/><circle cx="7.2" cy="7.25" r=".9" fill="currentColor" stroke="none"/><circle cx="7.2" cy="16.75" r=".9" fill="currentColor" stroke="none"/><path d="M11 7.25h5.8M11 16.75h5.8"/>',
  stack: '<path d="m12 3.5 8.5 4.7-8.5 4.7-8.5-4.7Z"/><path d="m3.5 12.2 8.5 4.7 8.5-4.7"/><path d="m3.5 16.2 8.5 4.7 8.5-4.7"/>',
  clock: '<circle cx="12" cy="12" r="8.8"/><path d="M12 7.4V12l3.1 1.9"/>',
  history: '<path d="M3.8 12a8.2 8.2 0 1 0 2.1-5.5L3.8 8.7"/><path d="M3.8 4.4v4.3h4.3"/><path d="M12 7.8V12l2.8 1.7"/>',
  gear: '<circle cx="12" cy="12" r="3.1"/><path d="M19.4 15a1.6 1.6 0 0 0 .32 1.76l.06.06a1.9 1.9 0 0 1-2.68 2.68l-.06-.06a1.6 1.6 0 0 0-1.76-.32 1.6 1.6 0 0 0-.96 1.46v.17a1.9 1.9 0 0 1-3.8 0v-.09a1.6 1.6 0 0 0-1.04-1.46 1.6 1.6 0 0 0-1.76.32l-.06.06a1.9 1.9 0 0 1-2.68-2.68l.06-.06a1.6 1.6 0 0 0 .32-1.76 1.6 1.6 0 0 0-1.46-.96h-.17a1.9 1.9 0 0 1 0-3.8h.09a1.6 1.6 0 0 0 1.46-1.04 1.6 1.6 0 0 0-.32-1.76l-.06-.06a1.9 1.9 0 0 1 2.68-2.68l.06.06a1.6 1.6 0 0 0 1.76.32h.08a1.6 1.6 0 0 0 .96-1.46v-.17a1.9 1.9 0 0 1 3.8 0v.09a1.6 1.6 0 0 0 .96 1.46 1.6 1.6 0 0 0 1.76-.32l.06-.06a1.9 1.9 0 0 1 2.68 2.68l-.06.06a1.6 1.6 0 0 0-.32 1.76v.08a1.6 1.6 0 0 0 1.46.96h.17a1.9 1.9 0 0 1 0 3.8h-.09a1.6 1.6 0 0 0-1.46.96Z"/>',
  plus: '<path d="M12 5v14M5 12h14"/>',
  play: '<path d="M7.5 5.4c0-.9.98-1.46 1.76-1l10.2 6.6a1.15 1.15 0 0 1 0 2l-10.2 6.6c-.78.46-1.76-.1-1.76-1Z"/>',
  edit: '<path d="M16.5 4.2a2.1 2.1 0 0 1 3 3L8.2 18.5 4 19.7l1.2-4.2Z"/><path d="m14.2 6.5 3 3"/>',
  pencil: '<path d="M16.5 4.2a2.1 2.1 0 0 1 3 3L8.2 18.5 4 19.7l1.2-4.2Z"/><path d="m14.2 6.5 3 3"/>',
  trash: '<path d="M4.5 6.8h15"/><path d="M9.3 6.8V5a1.5 1.5 0 0 1 1.5-1.5h2.4A1.5 1.5 0 0 1 14.7 5v1.8"/><path d="M6.4 6.8 7.3 19a2 2 0 0 0 2 1.8h5.4a2 2 0 0 0 2-1.8l.9-12.2"/><path d="M10.2 11v5.6M13.8 11v5.6"/>',
  download: '<path d="M12 4.2v11.3"/><path d="m7.8 11.6 4.2 4.2 4.2-4.2"/><path d="M4.5 16.5v1.8a2 2 0 0 0 2 2h11a2 2 0 0 0 2-2v-1.8"/>',
  upload: '<path d="M12 15.5V4.2"/><path d="m7.8 8.1 4.2-4.2 4.2 4.2"/><path d="M4.5 16.5v1.8a2 2 0 0 0 2 2h11a2 2 0 0 0 2-2v-1.8"/>',
  restore: '<path d="M4.2 12a7.8 7.8 0 1 0 2.3-5.5L4.2 8.8"/><path d="M4.2 4.5v4.3h4.3"/>',
  copy: '<rect x="8.8" y="8.8" width="11.2" height="11.2" rx="2.4"/><path d="M15.2 8.8V6.4A2.4 2.4 0 0 0 12.8 4H6.4A2.4 2.4 0 0 0 4 6.4v6.4a2.4 2.4 0 0 0 2.4 2.4h2.4"/>',
  check: '<path d="m5.2 12.6 4.4 4.4 9.2-9.6"/>',
  x: '<path d="m6.2 6.2 11.6 11.6M17.8 6.2 6.2 17.8"/>',
  folder: '<path d="M3.5 7.4A2.2 2.2 0 0 1 5.7 5.2h4l2 2.2h6.6a2.2 2.2 0 0 1 2.2 2.2v7.6a2.2 2.2 0 0 1-2.2 2.2H5.7a2.2 2.2 0 0 1-2.2-2.2Z"/>',
  file: '<path d="M14.2 3.5H7.4a2 2 0 0 0-2 2v13a2 2 0 0 0 2 2h9.2a2 2 0 0 0 2-2V8.2Z"/><path d="M14 3.5v4.9h4.6"/>',
  right: '<path d="m9.4 6.2 5.8 5.8-5.8 5.8"/>',
  left: '<path d="m14.6 6.2-5.8 5.8 5.8 5.8"/>',
  up: '<path d="M12 18.8V5.2M6.4 10.8 12 5.2l5.6 5.6"/>',
  send: '<path d="M12 18.2V5.8M6.8 11 12 5.8 17.2 11"/>',
  sun: '<circle cx="12" cy="12" r="4"/><path d="M12 2.8v2.1M12 19.1v2.1M4.9 4.9l1.5 1.5M17.6 17.6l1.5 1.5M2.8 12h2.1M19.1 12h2.1M4.9 19.1l1.5-1.5M17.6 6.4l1.5-1.5"/>',
  moon: '<path d="M20.2 14.4A8.3 8.3 0 1 1 9.6 3.8a6.7 6.7 0 0 0 10.6 10.6Z"/>',
  out: '<path d="M10 4.5H6.4a2 2 0 0 0-2 2v11a2 2 0 0 0 2 2H10"/><path d="m15.2 16 4.3-4-4.3-4"/><path d="M19.2 12H9.6"/>',
  refresh: '<path d="M19.8 11.4a7.8 7.8 0 0 0-13.5-4.7L4.2 8.8"/><path d="M4.2 4.6v4.2h4.2"/><path d="M4.2 12.6a7.8 7.8 0 0 0 13.5 4.7l2.1-2.1"/><path d="M19.8 19.4v-4.2h-4.2"/>',
  search: '<circle cx="10.8" cy="10.8" r="6.6"/><path d="m15.8 15.8 4.4 4.4"/>',
  alert: '<path d="M10.4 4.5 3.2 17.2a1.85 1.85 0 0 0 1.6 2.8h14.4a1.85 1.85 0 0 0 1.6-2.8L13.6 4.5a1.85 1.85 0 0 0-3.2 0Z"/><path d="M12 9.5v4.2"/><circle cx="12" cy="16.6" r=".85" fill="currentColor" stroke="none"/>',
  info: '<circle cx="12" cy="12" r="8.8"/><path d="M12 11.2v4.8"/><circle cx="12" cy="8.2" r=".9" fill="currentColor" stroke="none"/>',
  key: '<circle cx="8.4" cy="15.2" r="4.2"/><path d="m11.6 12 8.1-8.1"/><path d="m16.6 7 2.2 2.2"/><path d="m14 9.6 1.8 1.8"/>',
  lock: '<rect x="5" y="10.4" width="14" height="9.8" rx="2.6"/><path d="M8.3 10.4V7.5a3.7 3.7 0 0 1 7.4 0v2.9"/>',
  term: '<rect x="3.5" y="4.5" width="17" height="15" rx="2.6"/><path d="m7.6 9.6 3.1 2.5-3.1 2.5M12.6 15h3.8"/>',
  sparkle: '<path d="M11 3.6c.4 4.2 2.4 6.2 6.6 6.6-4.2.4-6.2 2.4-6.6 6.6-.4-4.2-2.4-6.2-6.6-6.6 4.2-.4 6.2-2.4 6.6-6.6Z"/><path d="M18 14.5c.2 1.8 1 2.6 2.8 2.8-1.8.2-2.6 1-2.8 2.8-.2-1.8-1-2.6-2.8-2.8 1.8-.2 2.6-1 2.8-2.8Z"/>',
  bell: '<path d="M6.4 10.2a5.6 5.6 0 1 1 11.2 0c0 4.6 1.6 6.2 2.2 6.8H4.2c.6-.6 2.2-2.2 2.2-6.8Z"/><path d="M9.8 19.6a2.3 2.3 0 0 0 4.4 0"/>',
  globe: '<circle cx="12" cy="12" r="8.8"/><ellipse cx="12" cy="12" rx="4" ry="8.8"/><path d="M3.5 12h17"/>',
  grid: '<rect x="4" y="4" width="6.8" height="6.8" rx="1.8"/><rect x="13.2" y="4" width="6.8" height="6.8" rx="1.8"/><rect x="4" y="13.2" width="6.8" height="6.8" rx="1.8"/><rect x="13.2" y="13.2" width="6.8" height="6.8" rx="1.8"/>',
  list: '<path d="M9 6.5h11M9 12h11M9 17.5h11"/><circle cx="5" cy="6.5" r="1" fill="currentColor" stroke="none"/><circle cx="5" cy="12" r="1" fill="currentColor" stroke="none"/><circle cx="5" cy="17.5" r="1" fill="currentColor" stroke="none"/>',
  db: '<ellipse cx="12" cy="6.2" rx="7.6" ry="2.8"/><path d="M4.4 6.2v11.6c0 1.55 3.4 2.8 7.6 2.8s7.6-1.25 7.6-2.8V6.2"/><path d="M4.4 12c0 1.55 3.4 2.8 7.6 2.8s7.6-1.25 7.6-2.8"/>',
  box: '<path d="M12 3.4 20 7.9v8.2l-8 4.5-8-4.5V7.9Z"/><path d="M12 12.2 20 7.9M12 12.2v8.4M12 12.2 4 7.9"/>',
  expand: '<path d="M14.8 4.5h4.7v4.7M19.5 4.5l-5.6 5.6M9.2 19.5H4.5v-4.7M4.5 19.5l5.6-5.6"/>',
  shrink: '<path d="M19.5 9.2h-4.7V4.5M14.8 9.2l5-5M4.5 14.8h4.7v4.7M9.2 14.8l-5 5"/>',
  link: '<path d="M10.2 13.8a4.2 4.2 0 0 0 6 .1l2.4-2.4a4.2 4.2 0 0 0-6-6l-1.3 1.3"/><path d="M13.8 10.2a4.2 4.2 0 0 0-6-.1l-2.4 2.4a4.2 4.2 0 0 0 6 6l1.3-1.3"/>',
  more: '<circle cx="6" cy="12" r="1.4" fill="currentColor" stroke="none"/><circle cx="12" cy="12" r="1.4" fill="currentColor" stroke="none"/><circle cx="18" cy="12" r="1.4" fill="currentColor" stroke="none"/>',
  bolt: '<path d="M13.2 3.2 5.4 13.4h5.8l-.8 7.4 8.2-10.2h-5.8Z"/>',
  drive: '<rect x="3.5" y="6" width="17" height="12" rx="2.8"/><path d="M3.5 13.8h17"/><circle cx="16.5" cy="16" r=".85" fill="currentColor" stroke="none"/><path d="M7.2 16h3.2"/>',
  cloudup: '<path d="M6.8 18.8H5.6a4.1 4.1 0 0 1-.4-8.15 5.7 5.7 0 0 1 11-1.35 4.2 4.2 0 0 1 2.2 7.8"/><path d="M12 20.2v-7.8M9 15.2l3-3 3 3"/>',
  activity: '<path d="M3.2 12.2h3.6l2.4-6.4 4.4 12.4 2.5-6h4.7"/>',
  shield: '<path d="M12 3.4 4.8 6.4v5.3c0 4.6 3 7.8 7.2 9.1 4.2-1.3 7.2-4.5 7.2-9.1V6.4Z"/><path d="m8.8 12.1 2.2 2.2 4.4-4.5"/>',
  calendar: '<rect x="3.8" y="5" width="16.4" height="15.2" rx="2.5"/><path d="M3.8 9.8h16.4M8.2 3.4v3M15.8 3.4v3"/>',
  archive: '<rect x="3.5" y="4.5" width="17" height="4.4" rx="1.4"/><path d="M5 8.9V18a2 2 0 0 0 2 2h10a2 2 0 0 0 2-2V8.9"/><path d="M9.6 13h4.8"/>',
  newchat: '<path d="M12.2 4.5H6.4a2.2 2.2 0 0 0-2.2 2.2v10.9a2.2 2.2 0 0 0 2.2 2.2h10.9a2.2 2.2 0 0 0 2.2-2.2v-5.8"/><path d="M17.2 4a1.85 1.85 0 0 1 2.6 2.6L12 14.4l-3.3.7.7-3.3Z"/>',
  chat: '<path d="M12 4.2c4.9 0 8.8 3.5 8.8 7.8s-3.9 7.8-8.8 7.8c-1.4 0-2.7-.3-3.9-.8l-4 1.2 1.1-3.4A7.4 7.4 0 0 1 3.2 12c0-4.3 3.9-7.8 8.8-7.8Z"/>',
  share: '<path d="M12 3.8v11M8.2 7.4 12 3.6l3.8 3.8"/><path d="M5.2 12.2v6a2 2 0 0 0 2 2h9.6a2 2 0 0 0 2-2v-6"/>',
  image: '<rect x="3.5" y="4.5" width="17" height="15" rx="2.6"/><circle cx="8.5" cy="9.5" r="1.4" fill="currentColor" stroke="none"/><path d="m4.5 17 4.8-4.8a1.4 1.4 0 0 1 2 0l2.2 2.2 2.3-2.3a1.4 1.4 0 0 1 2 0l2.7 2.8"/>',
  move: '<path d="M3.5 7.4A2.2 2.2 0 0 1 5.7 5.2h4l2 2.2h6.6a2.2 2.2 0 0 1 2.2 2.2v7.6a2.2 2.2 0 0 1-2.2 2.2H5.7a2.2 2.2 0 0 1-2.2-2.2Z"/><path d="M9.5 13.5h5.2M12.5 11.2l2.3 2.3-2.3 2.3"/>',
};
const IF = {
  home: '<path d="M11.2 3.5a1.3 1.3 0 0 1 1.6 0l8 6.4a1 1 0 0 1-.62 1.78H19v7.1a2 2 0 0 1-2 2h-3.1v-5.4a1.2 1.2 0 0 0-1.2-1.2h-1.4a1.2 1.2 0 0 0-1.2 1.2v5.4H7a2 2 0 0 1-2-2v-7.1H3.82a1 1 0 0 1-.62-1.78Z"/>',
  cloud: '<path d="M6.8 19.5h10.9a4.6 4.6 0 0 0 .75-9.14 6.1 6.1 0 0 0-11.75-1.5A4.85 4.85 0 0 0 6.8 19.5Z"/>',
  server: '<rect x="3.2" y="3.8" width="17.6" height="7" rx="2.4"/><rect x="3.2" y="13.2" width="17.6" height="7" rx="2.4"/><circle cx="7.2" cy="7.3" r="1.1" fill="#fff" fill-opacity=".85"/><circle cx="7.2" cy="16.7" r="1.1" fill="#fff" fill-opacity=".85"/><rect x="10.8" y="6.5" width="6.2" height="1.6" rx=".8" fill="#fff" fill-opacity=".55"/><rect x="10.8" y="15.9" width="6.2" height="1.6" rx=".8" fill="#fff" fill-opacity=".55"/>',
  stack: '<path d="m12 3.2 9 5-9 5-9-5Z"/><path d="m3 12.2 9 5 9-5" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"/><path d="m3 16.2 9 5 9-5" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"/>',
  clock: '<circle cx="12" cy="12" r="9.2"/><path d="M12 7.2V12l3.3 2" fill="none" stroke="#fff" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" stroke-opacity=".92"/>',
  history: '<circle cx="12.6" cy="12" r="8.2" fill-opacity=".22"/><path d="M4.2 12a8.2 8.2 0 1 0 2.1-5.5L4.2 8.7" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"/><path d="M4.2 4.4v4.3h4.3M12.4 7.8V12l2.8 1.7" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"/>',
  gear: '<path fill-rule="evenodd" d="M10.1 2.8a1.9 1.9 0 0 1 3.8 0v.1a1.6 1.6 0 0 0 2.7 1.14l.07-.07a1.9 1.9 0 0 1 2.68 2.68l-.07.07a1.6 1.6 0 0 0 1.14 2.7h.1a1.9 1.9 0 0 1 0 3.8h-.1a1.6 1.6 0 0 0-1.14 2.7l.07.07a1.9 1.9 0 0 1-2.68 2.68l-.07-.07a1.6 1.6 0 0 0-2.7 1.14v.1a1.9 1.9 0 0 1-3.8 0v-.1a1.6 1.6 0 0 0-2.7-1.14l-.07.07a1.9 1.9 0 0 1-2.68-2.68l.07-.07a1.6 1.6 0 0 0-1.14-2.7h-.1a1.9 1.9 0 0 1 0-3.8h.1a1.6 1.6 0 0 0 1.14-2.7l-.07-.07a1.9 1.9 0 0 1 2.68-2.68l.07.07a1.6 1.6 0 0 0 2.7-1.14ZM12 8.8a3.2 3.2 0 1 0 0 6.4 3.2 3.2 0 0 0 0-6.4Z"/>',
  alert: '<path d="M10.3 4.2a1.95 1.95 0 0 1 3.4 0l7.3 13a1.95 1.95 0 0 1-1.7 2.9H4.7A1.95 1.95 0 0 1 3 17.2Z"/><rect x="11.1" y="9" width="1.8" height="5" rx=".9" fill="#fff"/><circle cx="12" cy="16.6" r="1.05" fill="#fff"/>',
  check: '<circle cx="12" cy="12" r="9.4"/><path d="m8.2 12.3 2.5 2.5 5.2-5.4" fill="none" stroke="#fff" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"/>',
  key: '<path fill-rule="evenodd" d="M8.5 10.6a4.6 4.6 0 1 0 4.2 6.5l1.6-1.6h2.1v-2.1h2.1l1.9-1.9a1.4 1.4 0 0 0 0-2l-.9-.9a1.4 1.4 0 0 0-2 0l-4.9 4.9a4.6 4.6 0 0 0-4.1-2.9Zm-1.1 5.7a1.3 1.3 0 1 1 2.6 0 1.3 1.3 0 0 1-2.6 0Z"/>',
  lock: '<path d="M8.4 10.4V7.6a3.6 3.6 0 1 1 7.2 0v2.8" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round"/><rect x="4.8" y="10" width="14.4" height="10.4" rx="2.8"/><circle cx="12" cy="15.2" r="1.4" fill="#fff" fill-opacity=".85"/>',
  sparkle: '<path d="M11 3c.5 4.6 2.6 6.7 7.2 7.2-4.6.5-6.7 2.6-7.2 7.2-.5-4.6-2.6-6.7-7.2-7.2 4.6-.5 6.7-2.6 7.2-7.2Z"/><path d="M18 14c.25 2 1.15 2.9 3.15 3.15-2 .25-2.9 1.15-3.15 3.15-.25-2-1.15-2.9-3.15-3.15 2-.25 2.9-1.15 3.15-3.15Z" fill-opacity=".82"/>',
  bell: '<path d="M12 3.6a6 6 0 0 0-6 6c0 4.4-1.5 6-2.1 6.7a.8.8 0 0 0 .6 1.3h15a.8.8 0 0 0 .6-1.3c-.6-.7-2.1-2.3-2.1-6.7a6 6 0 0 0-6-6Z"/><path d="M9.6 19.2a2.5 2.5 0 0 0 4.8 0Z"/>',
  globe: '<circle cx="12" cy="12" r="9" fill-opacity=".22"/><circle cx="12" cy="12" r="8.8" fill="none" stroke="currentColor" stroke-width="1.8"/><ellipse cx="12" cy="12" rx="4" ry="8.8" fill="none" stroke="currentColor" stroke-width="1.6"/><path d="M3.5 12h17" fill="none" stroke="currentColor" stroke-width="1.6"/>',
  db: '<ellipse cx="12" cy="6" rx="7.8" ry="3"/><path d="M4.2 8.4v4.2c0 1.6 3.5 2.9 7.8 2.9s7.8-1.3 7.8-2.9V8.4c-1.7 1.3-4.6 2-7.8 2s-6.1-.7-7.8-2Z"/><path d="M4.2 14.4v3.4c0 1.6 3.5 2.9 7.8 2.9s7.8-1.3 7.8-2.9v-3.4c-1.7 1.3-4.6 2-7.8 2s-6.1-.7-7.8-2Z"/>',
  bolt: '<path d="M13.5 2.8 5 13.4h6l-.9 7.8L19 10.6h-6Z"/>',
  drive: '<rect x="3.2" y="5.5" width="17.6" height="13" rx="3"/><rect x="3.2" y="13" width="17.6" height="1.2" fill="#fff" fill-opacity=".35"/><circle cx="16.5" cy="16" r="1.05" fill="#fff" fill-opacity=".9"/><rect x="6.5" y="15.3" width="4" height="1.4" rx=".7" fill="#fff" fill-opacity=".6"/>',
  cloudup: '<path d="M6.8 19.2h10.8a4.5 4.5 0 0 0 .7-8.95 5.9 5.9 0 0 0-11.4-1.45A4.7 4.7 0 0 0 6.8 19.2Z"/><path d="M12 16.6v-5.8M9.5 13.3 12 10.8l2.5 2.5" fill="none" stroke="#fff" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"/>',
  activity: '<rect x="3" y="3.5" width="18" height="17" rx="4" fill-opacity=".22"/><path d="M4.2 12.2h3.1l2.2-5.6 4 10.8 2.2-5.2h4.1" fill="none" stroke="currentColor" stroke-width="2.1" stroke-linecap="round" stroke-linejoin="round"/>',
  shield: '<path d="M12 3 4.5 6.2v5.5c0 4.8 3.2 8.2 7.5 9.5 4.3-1.3 7.5-4.7 7.5-9.5V6.2Z"/><path d="m8.8 12.1 2.2 2.2 4.4-4.5" fill="none" stroke="#fff" stroke-width="2.1" stroke-linecap="round" stroke-linejoin="round"/>',
  archive: '<rect x="3.2" y="4.2" width="17.6" height="4.6" rx="1.6"/><path d="M4.8 10h14.4v7.8a2.2 2.2 0 0 1-2.2 2.2H7a2.2 2.2 0 0 1-2.2-2.2Z"/><rect x="9.3" y="12.6" width="5.4" height="1.8" rx=".9" fill="#fff" fill-opacity=".85"/>',
  search: '<circle cx="10.8" cy="10.8" r="6.8" fill-opacity=".22"/><circle cx="10.8" cy="10.8" r="6.6" fill="none" stroke="currentColor" stroke-width="2"/><path d="m15.8 15.8 4.4 4.4" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round"/>',
  file: '<path d="M14.2 3.2H7.4a2.2 2.2 0 0 0-2.2 2.2v13.2a2.2 2.2 0 0 0 2.2 2.2h9.2a2.2 2.2 0 0 0 2.2-2.2V8Z"/><path d="M14 3.4V8h4.6" fill="#fff" fill-opacity=".4"/>',
  share: '<path d="M12 3.8v10.5M8.2 7.4 12 3.6l3.8 3.8" fill="none" stroke="currentColor" stroke-width="2.1" stroke-linecap="round" stroke-linejoin="round"/><path d="M5 12v6a2.2 2.2 0 0 0 2.2 2.2h9.6A2.2 2.2 0 0 0 19 18v-6" fill="none" stroke="currentColor" stroke-width="2.1" stroke-linecap="round"/>',
};
const icon = (n, s = 18, cls = '', sw) => {
  if (sw === 'fill') {
    const body = IF[n];
    if (body) return `<svg class="i fill ${cls}" width="${s}" height="${s}" viewBox="0 0 24 24" fill="currentColor" stroke="none" aria-hidden="true">${body}</svg>`;
  }
  const stAttr = typeof sw === 'number' ? ` style="stroke-width:${sw}"` : '';
  return `<svg class="i ${cls}" width="${s}" height="${s}" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-linecap="round" stroke-linejoin="round"${stAttr} aria-hidden="true">${I[n] || ''}</svg>`;
};
const ficon = (n, s = 18, cls = '') => icon(n, s, cls, 'fill');
// Multi-layer Apple-style glyphs designed specifically for colored gradient tiles
const TILE_IC = {
  cloud: '<path d="M6.8 18.8h10.8a4.2 4.2 0 0 0 .68-8.34A5.8 5.8 0 0 0 6.7 9.1a4.5 4.5 0 0 0 .1 9.7Z" fill="#fff" fill-opacity=".95"/><path d="M8.4 16.5h7.6a2.3 2.3 0 0 0 .3-4.56 3.5 3.5 0 0 0-6.7-.7A2.6 2.6 0 0 0 8.4 16.5Z" fill="#fff" fill-opacity=".35"/>',
  cloud_warn: '<path d="M6.4 18.6h7.2a4.8 4.8 0 0 1 6.7-5.6 5.6 5.6 0 0 0-11-3.8A4.4 4.4 0 0 0 6.4 18.6Z" fill="#fff" fill-opacity=".94"/><circle cx="17.8" cy="16.8" r="3.6" fill="#fff"/><path d="M17.8 15.1v2" stroke="#f58200" stroke-width="1.6" stroke-linecap="round"/><circle cx="17.8" cy="18.6" r=".8" fill="#f58200"/>',
  server: '<rect x="3.4" y="4.2" width="17.2" height="6.6" rx="2.2" fill="#fff" fill-opacity=".95"/><rect x="3.4" y="13.2" width="17.2" height="6.6" rx="2.2" fill="#fff" fill-opacity=".55"/><circle cx="7.2" cy="7.5" r="1.15" fill="#24b047"/><circle cx="7.2" cy="16.5" r="1.15" fill="#fff"/><rect x="10.6" y="6.8" width="6.6" height="1.4" rx=".7" fill="#24b047" fill-opacity=".45"/><rect x="10.6" y="15.8" width="6.6" height="1.4" rx=".7" fill="#fff" fill-opacity=".75"/>',
  activity: '<path d="M3 13h3.4l2.4-6.2 4.2 10.6 2.4-5.4H21v4.5a3 3 0 0 1-3 3H6a3 3 0 0 1-3-3Z" fill="#fff" fill-opacity=".22"/><path d="M3 13h3.4l2.4-6.2 4.2 10.6 2.4-5.4H21" fill="none" stroke="#fff" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"/>',
  cloudup: '<path d="M6.6 18.6h10.8a4.2 4.2 0 0 0 .68-8.34A5.8 5.8 0 0 0 6.6 9a4.5 4.5 0 0 0 0 9.6Z" fill="#fff" fill-opacity=".42"/><path d="M12 18.2v-6.8M8.8 14.2 12 11l3.2 3.2" fill="none" stroke="#fff" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"/>',
  alert: '<path d="M10.4 4.5a1.85 1.85 0 0 1 3.2 0l7 12.4a1.85 1.85 0 0 1-1.6 2.8H5a1.85 1.85 0 0 1-1.6-2.8Z" fill="#fff" fill-opacity=".95"/><rect x="11.1" y="9.2" width="1.8" height="4.8" rx=".9" fill="#e62b21"/><circle cx="12" cy="16.4" r="1" fill="#e62b21"/>',
};
const tileIcon = (n, color, cls = 'ic', s = 18) => `<span class="${cls} tile-ic ${color}"><svg width="${s}" height="${s}" viewBox="0 0 24 24" aria-hidden="true">${TILE_IC[n] || IF[n] || ''}</svg></span>`;
const APPICON = (s = 18) => {
  const id = ++_gid;
  return `<svg width="${s}" height="${s}" viewBox="0 0 24 24" aria-hidden="true"><defs><linearGradient id="acg${id}" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="#ffffff"/><stop offset="1" stop-color="#dbeafe"/></linearGradient></defs><path d="M6.8 18.8h10.6a4.2 4.2 0 0 0 .68-8.34A6 6 0 0 0 6.4 9.2 4.75 4.75 0 0 0 6.8 18.8Z" fill="url(#acg${id})"/><path d="M12 16.2v-5.2M9.6 13.4 12 11l2.4 2.4" fill="none" stroke="#0066e0" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"/></svg>`;
};
const FOLDER = (s = 64) => {
  const id = ++_gid;
  return `<svg width="${s}" height="${s * .8125}" viewBox="0 0 64 52" aria-hidden="true"><defs><linearGradient id="fdb${id}" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="#58b0fa"/><stop offset="1" stop-color="#2b82e3"/></linearGradient><linearGradient id="fdf${id}" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="#89ceff"/><stop offset=".55" stop-color="#5ab3fa"/><stop offset="1" stop-color="#3c96ee"/></linearGradient></defs><path d="M4 9.5A5.5 5.5 0 0 1 9.5 4h12.6a4.4 4.4 0 0 1 3.1 1.28l2.5 2.44A4.4 4.4 0 0 0 30.8 9H54.5A5.5 5.5 0 0 1 60 14.5V22H4Z" fill="url(#fdb${id})"/><rect x="4" y="13.5" width="56" height="34.5" rx="5.5" fill="url(#fdf${id})"/><path d="M9.5 14.3h45" stroke="#fff" stroke-opacity=".55" stroke-width="1.1" stroke-linecap="round"/><path d="M5 42.5h54" stroke="#1860b8" stroke-opacity=".14" stroke-width="1"/><path d="M4.6 44.5A5.5 5.5 0 0 0 9.5 48h45a5.5 5.5 0 0 0 4.9-3.5" fill="none" stroke="#1b65c4" stroke-opacity=".28" stroke-width="1"/></svg>`;
};
const isImg = (name) => /\.(png|jpe?g|gif|webp|svg|bmp|ico|avif)$/i.test(String(name || ''));
// File icons: gradient, what is drawn on the page (a key of I or DOC_ART, or letters), extensions.
const DOC_ART = {
  text: '<path d="M4.5 6h15M4.5 11h15M4.5 16h9"/>',
  code: '<path d="m8.2 6.5-5.4 5.5 5.4 5.5M15.8 6.5l5.4 5.5-5.4 5.5"/>',
  play: '<path d="M7.5 5.2v13.6L19 12Z" fill="#fff"/>',
  music: '<path d="M9 17.5V6l10-2v11.5"/><circle cx="6.4" cy="17.5" r="2.6" fill="#fff"/><circle cx="16.4" cy="15.5" r="2.6" fill="#fff"/>',
  book: '<path d="M12 6.6C9.8 5 6.8 4.6 3.4 4.9v13c3.4-.3 6.4.1 8.6 1.7 2.2-1.6 5.2-2 8.6-1.7v-13c-3.4-.3-6.4.1-8.6 1.7ZM12 6.6v13"/>',
  data: '<ellipse cx="12" cy="6" rx="7.5" ry="3"/><path d="M4.5 6v12c0 1.7 3.4 3 7.5 3s7.5-1.3 7.5-3V6M4.5 12c0 1.7 3.4 3 7.5 3s7.5-1.3 7.5-3"/>',
  box: '<path d="m12 3 8.2 4.4v9.2L12 21l-8.2-4.4V7.4ZM3.8 7.4 12 12l8.2-4.6M12 12v9"/>',
  mail: '<rect x="3" y="5" width="18" height="14" rx="2.4"/><path d="m3.8 7 8.2 6.2L20.2 7"/>',
  disc: '<circle cx="12" cy="12" r="9"/><circle cx="12" cy="12" r="2.4"/>',
};
const DOC_KINDS = {
  ZST: ['#54b2ff', '#0a6ee8', 'archive'], GZ: ['#44d4e6', '#0c98b5', 'archive'], TAR: ['#8580ff', '#524ce0', 'archive'],
  ENC: ['#ffbe55', '#f58200', 'lock'], SHA: ['#b8bac2', '#7e808a', 'shield'],
  WORD: ['#4f94f0', '#1c55b8', 'W', 'doc docx docm dot dotx wps wpt odt rtf pages'],
  EXCEL: ['#3cc182', '#0f7a43', 'X', 'xls xlsx xlsm xlsb xlt xltx et ett ods csv tsv numbers'],
  PPT: ['#ff8a5c', '#cf4420', 'P', 'ppt pptx pptm pps ppsx pot potx dps dpt odp key'],
  PDF: ['#ff6b62', '#d3221c', 'PDF', 'pdf'],
  TEXT: ['#9aa7ba', '#5f6d82', 'text', 'txt md markdown log tex bib nfo srt ass vtt'],
  BOOK: ['#d3a06c', '#96622f', 'book', 'epub mobi azw azw3 caj nh kdh chm djvu'],
  IMG: ['#ff6b93', '#e02d64', 'image', 'png jpg jpeg jpe gif webp svg bmp ico avif heic heif tif tiff raw cr2 cr3 nef arw dng'],
  DESIGN: ['#c58cff', '#8038d6', 'edit', 'psd psb ai eps sketch fig xd indd cdr dwg dxf vsd vsdx drawio'],
  VIDEO: ['#a07bff', '#5b32d6', 'play', 'mp4 mov mkv avi wmv flv webm m4v mpg mpeg 3gp rmvb'],
  AUDIO: ['#ff7ac0', '#d42a86', 'music', 'mp3 wav flac aac m4a ogg opus wma ape amr aiff mid'],
  ZIP: ['#f2c04d', '#b97f0c', 'archive', 'zip rar 7z bz2 xz tgz tbz txz lz4 cab'],
  CODE: ['#4cc9c0', '#157f86', 'code', 'js mjs cjs ts jsx tsx vue py ipynb go rs java kt c h cpp hpp cc cs php rb swift r m lua pl sh bash zsh bat cmd ps1 html htm css scss less json jsonl xml yaml yml toml ini conf cfg env'],
  DATA: ['#6f9bd1', '#39639b', 'data', 'sql db sqlite sqlite3 mdb accdb dump bak rdb parquet sav dta mat'],
  APP: ['#7d8796', '#454d5a', 'box', 'exe msi apk ipa dmg pkg deb rpm appimage jar'],
  DISC: ['#8b93a3', '#525a69', 'disc', 'iso img vmdk qcow2 vhd vhdx'],
  FONT: ['#8d99a8', '#55606e', 'Aa', 'ttf otf woff woff2 ttc'],
  MAIL: ['#5cc0f5', '#1b81c4', 'mail', 'eml msg mbox ics vcf'],
  CERT: ['#e5b254', '#a87414', 'key', 'pem crt cer pfx p12 pub'],
  FILE: ['#b8bac2', '#7e808a', 'file'],
};
const EXT_KIND = new Map(Object.entries(DOC_KINDS).flatMap(([k, d]) => (d[3] || '').split(' ').filter(Boolean).map(x => [x, k])));
// [kind, label]. Snapshots keep their own names: db.sql.zst.enc is ENC, not SQL.
const docKind = (name) => {
  const n = String(name || '').toLowerCase();
  const own = /\.sha256$/.test(n) ? 'SHA' : /\.enc$/.test(n) ? 'ENC' : /\.zst$/.test(n) ? 'ZST' : /\.gz$/.test(n) ? 'GZ' : /\.tar$/.test(n) ? 'TAR' : '';
  if (own) return [own, own === 'SHA' ? 'SHA256' : own];
  const ext = (n.match(/\.([a-z0-9]{1,8})$/) || [])[1] || '';
  // an unknown ending is shown when it looks like one, not for "report.2024"
  return [EXT_KIND.get(ext) || 'FILE', ext.length <= 6 && /[a-z]/.test(ext) || EXT_KIND.has(ext) ? ext.toUpperCase() : 'FILE'];
};
function DOC(name, s = 48) {
  const [kind, label] = docKind(name);
  const [c1, c2, g] = DOC_KINDS[kind];
  const id = ++_gid;
  const font = `font-family="-apple-system,BlinkMacSystemFont,'SF Pro Text','Segoe UI',Roboto,sans-serif"`;
  const art = DOC_ART[g] || I[g];
  return `<svg width="${s}" height="${s * 1.2}" viewBox="0 0 40 48" aria-hidden="true"><defs><linearGradient id="dg${id}" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="${c1}"/><stop offset="1" stop-color="${c2}"/></linearGradient></defs>
    <path d="M7 1.5h18a3 3 0 0 1 2.12.88l9.5 9.5A3 3 0 0 1 37.5 14v27.5a5 5 0 0 1-5 5H7a5 5 0 0 1-5-5v-35a5 5 0 0 1 5-5Z" fill="url(#dg${id})"/>
    <path d="M25.8 1.6V9.5A3.2 3.2 0 0 0 29 12.7h8.4" fill="#fff" fill-opacity=".3"/>
    ${art ? `<g transform="translate(11.5 14.5) scale(.71)" fill="none" stroke="#fff" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" stroke-opacity=".95">${art}</g>`
      : `<text x="20" y="${g.length > 2 ? 28 : 30}" text-anchor="middle" font-size="${[0, 20, 16, 12][g.length]}" font-weight="800" fill="#fff" ${font}>${g}</text>`}
    <rect x="6.5" y="34" width="27" height="8.5" rx="4.25" fill="#000" fill-opacity=".16"/>
    <text x="20" y="40.3" text-anchor="middle" font-size="${label.length > 6 ? 4.8 : 5.8}" font-weight="700" letter-spacing=".45" fill="#fff" fill-opacity=".96" ${font}>${label}</text>
  </svg>`;
}
const snapParts = (name) => { const m = String(name).match(/-(\d{4})(\d\d)(\d\d)-(\d\d)(\d\d)(\d\d)(\..+)$/); return m ? { when: `${m[1]}-${m[2]}-${m[3]} ${m[4]}:${m[5]}:${m[6]}`, ext: m[7] } : null; };
const midEll = (t, max = 30) => { t = String(t); if (t.length <= max) return t; const keep = max - 1, head = Math.ceil(keep * .56); return t.slice(0, head) + '…' + t.slice(t.length - (keep - head)); };
const PAL = ['#0a84ff', '#bf5af2', '#ff9f0a', '#30d158', '#ff375f', '#40c8e0', '#5e5ce6', '#ffd60a'];
const hashColor = (s) => { let h = 0; for (const c of String(s)) h = (h * 31 + c.charCodeAt(0)) | 0; return PAL[Math.abs(h) % PAL.length]; };
const initial = (s) => (String(s || '?').trim()[0] || '?').toUpperCase();

const valid = (t) => t && !String(t).startsWith('0001');
function bytes(n) {
  if (!n || n < 0) return n < 0 ? '—' : '0 B';
  const u = ['B', 'KB', 'MB', 'GB', 'TB', 'PB']; let i = 0;
  while (n >= 1000 && i < u.length - 1) { n /= 1024; i++; }
  return (i === 0 || n >= 100 ? n.toFixed(0) : n.toFixed(1)) + ' ' + u[i];
}
function ago(t) {
  if (!valid(t)) return '从未';
  const s = (Date.now() - new Date(t)) / 1000;
  if (s < 0) return until(t);
  if (s < 45) return '刚刚';
  if (s < 3600) return Math.round(s / 60) + ' 分钟前';
  if (s < 86400) return Math.round(s / 3600) + ' 小时前';
  if (s < 86400 * 30) return Math.round(s / 86400) + ' 天前';
  return fmt(t);
}
function until(t) {
  if (!valid(t)) return '—';
  const s = (new Date(t) - Date.now()) / 1000;
  if (s <= 30) return '即将';
  if (s < 3600) return Math.round(s / 60) + ' 分钟后';
  if (s < 86400) { const h = Math.floor(s / 3600), m = Math.floor((s % 3600) / 60); return h + ' 小时' + (m ? ' ' + m + ' 分' : '') + '后'; }
  return Math.round(s / 86400) + ' 天后';
}
const pad = (n) => String(n).padStart(2, '0');
function fmt(t, year) {
  if (!valid(t)) return '—';
  const d = new Date(t);
  return (year ? d.getFullYear() + '/' : '') + (d.getMonth() + 1) + '/' + d.getDate() + ' ' + pad(d.getHours()) + ':' + pad(d.getMinutes());
}
const hm = (t) => { const d = new Date(t); return pad(d.getHours()) + ':' + pad(d.getMinutes()); };
function dayLabel(t) {
  const d = new Date(t), n = new Date();
  const diff = Math.round((new Date(d.getFullYear(), d.getMonth(), d.getDate()) - new Date(n.getFullYear(), n.getMonth(), n.getDate())) / 86400000);
  return diff === 0 ? '今天' : diff === 1 ? '明天' : (d.getMonth() + 1) + '月' + d.getDate() + '日';
}
function dur(a, b) {
  if (!valid(a)) return '—';
  const s = Math.max(0, ((valid(b) ? new Date(b) : new Date()) - new Date(a)) / 1000);
  if (s < 60) return Math.round(s) + ' 秒';
  if (s < 3600) return Math.floor(s / 60) + ' 分 ' + Math.round(s % 60) + ' 秒';
  return Math.floor(s / 3600) + ' 时 ' + Math.round((s % 3600) / 60) + ' 分';
}
const WD = ['日', '一', '二', '三', '四', '五', '六'];
const sched = (s) => !s ? '—' : ({ manual: '仅手动', hourly: `每 ${s.every} 小时`, daily: `每天 ${s.time}`, weekly: `每周${WD[s.weekday]} ${s.time}` }[s.kind] || '—');
const STATUS = { success: '成功', failed: '失败', running: '运行中', queued: '排队中' };
const PHASE = { starting: '准备中', pre: '执行前置命令', dump: '导出数据库', upload: '打包上传中', download: '下载解压中', prune: '清理旧快照', post: '执行后置命令', done: '已结束' };
const st = (s, txt) => s ? `<span class="st ${esc(s)}"><span class="dot ${esc(s)}"></span>${txt || STATUS[s] || esc(s)}</span>` : '<span class="faint">未运行</span>';
const stIcon = (s) => `<span class="badge-ic ${esc(s)}">${icon({ success: 'check', failed: 'x', running: 'refresh', queued: 'clock' }[s] || 'clock', 17, '', 2.2)}</span>`;

// ================= api =================
async function api(method, url, body) {
  const opt = { method, headers: {}, credentials: 'same-origin' };
  if (body !== undefined) { opt.headers['Content-Type'] = 'application/json'; opt.body = JSON.stringify(body); }
  const r = await fetch(url, opt);
  let data = null;
  try { data = await r.json(); } catch (e) {}
  if (r.status === 401 && url !== '/api/login') { showLogin(); throw new Error('请先登录'); }
  if (r.status === 503 && data && data.standby && !S.me) showStandby(data.standby);
  if (!r.ok) throw Object.assign(new Error((data && data.error) || `请求失败（${r.status}）`), { data });
  return data;
}
const GET = (u) => api('GET', u);

// ================= toast / sheets =================
function toast(msg, type = 'success') {
  const el = document.createElement('div');
  el.className = 'toast ' + type;
  el.innerHTML = `<span class="ti">${icon(type === 'success' ? 'check' : type === 'error' ? 'x' : 'info', 12, '', 3)}</span><span class="ell">${esc(msg)}</span>`;
  const box = $('#toasts');
  box.prepend(el);
  while (box.children.length > 3) box.lastChild.remove();
  setTimeout(() => { el.classList.add('out'); setTimeout(() => el.remove(), 350); }, type === 'error' ? 4500 : 2400);
}

const layers = [];
function sheet({ title, sub = '', body = '', foot = '', size = '', flush = false, gray = false, onClose }) {
  const root = document.createElement('div');
  root.innerHTML = `<div class="veil"></div><div class="sheet-wrap"><div class="sheet ${size}" role="dialog">
    <div class="s-head"><div style="min-width:0"><h3>${title}</h3>${sub ? `<div class="sub">${sub}</div>` : ''}</div><button class="iconbtn x" data-close aria-label="关闭">${icon('x', 16, '', 2.2)}</button></div>
    <div class="s-body ${flush ? 'flush' : ''} ${gray ? 'gray' : ''}">${body}</div>${foot ? `<div class="s-foot">${foot}</div>` : ''}
  </div></div>`;
  const L = { el: root, close() {
    if (!root.isConnected || L.closing) return;
    L.closing = true;
    $('.veil', root).classList.add('out'); $('.sheet', root).classList.add('out');
    layers.splice(layers.indexOf(L), 1);
    setTimeout(() => root.remove(), 220);
    onClose && onClose();
  } };
  root.addEventListener('click', (e) => { if (e.target.classList.contains('sheet-wrap') || e.target.classList.contains('veil') || e.target.closest('[data-close]')) L.close(); });
  $('#layers').appendChild(root);
  layers.push(L);
  setTimeout(() => { const f = $('[autofocus]', root); f && f.focus(); }, 60);
  return L;
}

function confirmDlg({ title, body, ok = '确定', danger = false, requireText = '' }) {
  return new Promise((resolve) => {
    let done = false;
    const d = sheet({
      title, body: `<div class="muted" style="font-size:var(--fs-base);line-height:1.6">${body}</div>${requireText ? `<div class="field" style="margin-top:16px"><label>输入「${esc(requireText)}」以确认</label><input class="inp" id="cf-t" autofocus autocomplete="off"></div>` : ''}`,
      foot: `<button class="btn gray" data-close>取消</button><button class="btn ${danger ? 'solid-red' : 'pri'}" id="cf-ok" ${requireText ? 'disabled' : ''}>${ok}</button>`,
      onClose: () => { if (!done) resolve(false); },
    });
    const okb = $('#cf-ok', d.el);
    if (requireText) $('#cf-t', d.el).oninput = (e) => okb.disabled = e.target.value !== requireText;
    okb.onclick = () => { done = true; d.close(); resolve(true); };
    if (!requireText) setTimeout(() => okb.focus(), 60);
  });
}
async function copyText(text) {
  try { await navigator.clipboard.writeText(text); }
  catch (e) { const ta = document.createElement('textarea'); ta.value = text; ta.style.cssText = 'position:fixed;opacity:0'; document.body.appendChild(ta); ta.select(); document.execCommand('copy'); ta.remove(); }
  toast('已复制');
}
async function busy(btn, fn) {
  if (!btn) return fn();
  const html = btn.innerHTML, w = btn.offsetWidth;
  btn.disabled = true; btn.style.minWidth = w + 'px'; btn.innerHTML = '<span class="spin"></span>';
  try { return await fn(); } finally { if (btn.isConnected) { btn.disabled = false; btn.innerHTML = html; btn.style.minWidth = ''; } }
}

// context menu
function ctxMenu(x, y, items, entry) {
  closeCtx();
  const m = document.createElement('div');
  m.className = 'ctx'; m.id = 'ctx';
  const veil = document.createElement('div'); veil.className = 'ctx-veil'; veil.id = 'ctx-veil'; // phones show a bottom sheet
  document.body.appendChild(veil);
  m.innerHTML = (entry ? `<div class="ctx-h"><b class="ell">${esc(entry.label || entry.name)}</b>${entry.dir || entry.size < 0 ? '' : `<span>${bytes(entry.size)}</span>`}</div>` : '') + items.map((it, i) => it === '-' ? '<hr>' : `<button data-i="${i}" class="${it.danger ? 'red' : ''}">${icon(it.icon, 15)}${esc(it.label)}</button>`).join('');
  document.body.appendChild(m);
  const r = m.getBoundingClientRect();
  m.style.left = Math.min(x, innerWidth - r.width - 8) + 'px';
  m.style.top = Math.max(8, Math.min(y, innerHeight - r.height - 8)) + 'px';
  m.onclick = (e) => { const b = e.target.closest('[data-i]'); if (!b) return; closeCtx(); items[+b.dataset.i].run(); };
}
function closeCtx() { $('#ctx')?.remove(); $('#ctx-veil')?.remove(); }
document.addEventListener('click', (e) => { if (!e.target.closest('#ctx')) closeCtx(); });
window.addEventListener('blur', closeCtx);

document.addEventListener('keydown', (e) => {
  if (e.key === 'Escape' && (VIEW || $('#ctx') || layers.length || S.aiOpen)) {
    e.preventDefault(); // handled: it must not also end the selection below
    if (VIEW) closeViewer();
    else if ($('#ctx')) closeCtx();
    else if (layers.length) layers[layers.length - 1].close();
    else GB.toggleAI(false);
  }
  if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === 'k' && S.me) { e.preventDefault(); GB.toggleAI(); }
});

// ================= state & routing =================
const S = { me: null, timer: null, aiOpen: false, overview: null, storage: null };
window.GB = {};
function setRefresh(fn, ms, el) {
  if (el && !el.isConnected) return; // a newer page has replaced this one
  clearInterval(S.timer); S.timer = fn ? setInterval(() => { if (!document.hidden) fn(); }, ms) : null;
}

const routes = [
  [/^\/?$/, pageOverview, 'overview'],
  [/^\/drive(?:\/(.*))?$/, pageDrive, 'drive'],
  [/^\/trash$/, pageTrash, 'trash'],
  [/^\/agents$/, pageAgents, 'agents'],
  [/^\/agents\/(\w+)$/, pageAgent, 'agents'],
  [/^\/jobs$/, pageJobs, 'jobs'],
  [/^\/jobs\/(\w+)$/, pageJob, 'jobs'],
  [/^\/runs$/, pageRuns, 'runs'],
  [/^\/settings$/, pageSettings, 'settings'],
];
const here = () => location.hash.replace(/^#/, '') || '/';
async function router() {
  if (!S.me) return;
  setRefresh(null); closeCtx();
  for (const [re, fn, nav] of routes) {
    const m = here().match(re);
    if (!m) continue;
    $$('.nav a').forEach(a => a.classList.toggle('on', a.dataset.nav === nav || (a.dataset.nav === 'more' && ['trash', 'runs', 'settings'].includes(nav))));
    const main = $('#main');
    const el = document.createElement('div');
    main.replaceChildren(el);
    try { await fn(el, ...m.slice(1)); }
    catch (e) { el.innerHTML = `<div class="page"><div class="card empty"><div class="art">${ficon('alert', 28)}</div><h4>加载失败</h4><p>${esc(e.message)}</p><button class="btn pri" onclick="location.reload()">重新加载</button></div></div>`; }
    return;
  }
  location.hash = '#/';
}
window.addEventListener('hashchange', () => { router(); window.scrollTo({ top: 0 }); });
const go = (h) => { location.hash = h; };
GB.go = go;

// ================= shell =================
function renderShell() {
  const dark = document.documentElement.dataset.theme === 'dark';
  const nav = (k, h, ic, label, c = '', cls = '') => `<a href="${h}" data-nav="${k}" class="${cls}">${icon(ic, 20, 'off-ic')}${ficon(ic, 20, 'on-ic')}<span>${label}</span>${c}</a>`;
  $('#app').innerHTML = `<div class="app">
    <aside class="side">
      <div class="brand"><div class="appicon">${APPICON(24)}</div><b>GBackup</b></div>
      <nav class="nav">
        ${nav('overview', '#/', 'home', '概览')}
        ${nav('drive', '#/drive', 'cloud', '云盘')}
        ${nav('trash', '#/trash', 'trash', '回收站', '<span class="c" id="nc-t"></span>', 'hide-m')}
        <div class="cap">管理</div>
        ${nav('agents', '#/agents', 'server', '服务器', '<span class="c" id="nc-a"></span>')}
        ${nav('jobs', '#/jobs', 'stack', '备份任务', '<span class="c" id="nc-j"></span>')}
        ${nav('runs', '#/runs', 'history', '运行记录', '', 'hide-m')}
        ${nav('settings', '#/settings', 'gear', '设置', '', 'hide-m')}
        <a href="#" class="only-m" data-nav="more" onclick="GB.moreMenu();return false">${icon('more', 20)}<span>更多</span></a>
      </nav>
      <div class="side-foot">
        <div class="quota" id="quota" onclick="GB.go('#/drive')"><div class="t">${ficon('drive', 16)}存储空间</div><div class="sbar slim"><i style="width:0"></i></div><div class="s">正在读取…</div></div>
        <div class="side-tools">
          <button class="iconbtn" onclick="GB.toggleTheme()" title="切换外观">${icon(dark ? 'sun' : 'moon', 17)}</button>
          <button class="iconbtn" onclick="GB.logout()" title="退出登录">${icon('out', 17)}</button>
          <span class="v">v${esc(S.me.version)}</span>
        </div>
      </div>
    </aside>
    <main class="main"><div class="wrap" id="main"></div></main>
  </div>`;
  renderFab();
  updateQuota();
}
function updateTop(ov) {
  if (!ov) return;
  S.overview = ov;
  const a = $('#nc-a'), j = $('#nc-j'), t = $('#nc-t');
  if (a) a.textContent = ov.agents.total || '';
  if (j) j.textContent = ov.jobs.total || '';
  if (t) t.textContent = ov.trash_count || '';
}
async function loadStorage(refresh) {
  try { S.storage = await GET('/api/storage' + (refresh ? '?refresh=1' : '')); } catch (e) {}
  updateQuota();
  if (refresh && searchingAll()) runSearch(0); // something was moved, deleted or uploaded
  return S.storage;
}
function storageSegments(s) {
  const base = s.total > 0 ? s.total : Math.max(s.backup, 1);
  const segs = (s.agents || []).slice(0, 6).map((g, i) => ({ name: g.name, bytes: g.bytes, color: PAL[i % PAL.length] }));
  const rest = (s.agents || []).slice(6).reduce((a, g) => a + g.bytes, 0);
  if (rest) segs.push({ name: '其他服务器', bytes: rest, color: '#8e8e93' });
  const other = s.total > 0 ? Math.max(0, s.used - s.backup) : 0;
  if (other > 0) segs.push({ name: '非备份文件', bytes: other, color: 'var(--label-4)' });
  return { base, segs };
}
function updateQuota() {
  const q = $('#quota'); if (!q) return;
  const s = S.storage;
  if (!s) return;
  if (!s.configured) { q.querySelector('.s').innerHTML = '<span style="color:var(--orange)">还未连接 Google Drive</span>'; return; }
  const { base, segs } = storageSegments(s);
  q.querySelector('.sbar').innerHTML = segs.map(g => `<i style="width:${Math.max(.5, g.bytes / base * 100)}%;background:${g.color}"></i>`).join('');
  q.querySelector('.s').textContent = s.total > 0 ? `已使用 ${bytes(s.used)}，共 ${bytes(s.total)}` : `备份占用 ${bytes(s.backup)} · 共享存储池`;
}
GB.toggleTheme = () => {
  const next = document.documentElement.dataset.theme === 'dark' ? 'light' : 'dark';
  document.documentElement.dataset.theme = next;
  try { localStorage.setItem('gb-theme', next); } catch (e) {}
  renderShell(); updateTop(S.overview); router(); if (S.aiOpen) { renderChat(); }
};
// the phone layout has no room for these in the tab bar
GB.moreMenu = () => {
  const dark = document.documentElement.dataset.theme === 'dark', trash = S.overview?.trash_count;
  const items = [
    ['history', '运行记录', '', () => GB.go('#/runs')],
    ['trash', '回收站', trash ? trash + ' 项' : '', () => GB.go('#/trash')],
    ['gear', '设置', '', () => GB.go('#/settings')],
    [dark ? 'sun' : 'moon', dark ? '切换到浅色' : '切换到深色', '', GB.toggleTheme],
    ['out', '退出登录', '', GB.logout],
  ];
  const d = sheet({ title: '更多', gray: true, body: `<div class="list more-list">${items.map(([ic, label, note], i) => `<div class="li go" data-i="${i}">${icon(ic, 20)}<div class="grow t">${label}</div><span class="small faint">${note}</span></div>`).join('')}</div><div class="xs faint" style="text-align:center;margin-top:14px">GBackup v${esc(S.me.version)}</div>` });
  $$('[data-i]', d.el).forEach(x => x.onclick = () => { d.close(); items[+x.dataset.i][3](); });
};
GB.logout = async () => { await api('POST', '/api/logout').catch(() => {}); showLogin(); };

// ================= login =================
// Shown by a standby panel while the active one is unreachable.
function showStandby(info) {
  if ($('#sb')) return;
  $('#app').innerHTML = `<div class="login"><form class="login-box" id="sb">
      <div class="appicon">${APPICON(58)}</div>
      <h1>主面板失联</h1>
      <p id="sb-t"></p>
      <div class="stack" style="width:100%;margin-top:6px"><input class="inp" type="password" id="sb-pw" placeholder="管理员密码" autocomplete="current-password"><button class="btn" id="sb-go" type="submit">不等了，立即接管</button>
      <p class="xs faint">只有确定主面板已经停止工作时才手动接管，否则两台面板可能同时运行备份。</p></div>
    </form></div>`;
  const draw = (x) => {
    $('#sb-t').textContent = !x.synced ? '这台备用面板还没有同步过数据，请先恢复主面板。' : x.wait > 0 ? `当前是备用面板，约 ${x.wait} 秒后自动接管…` : x.blocked ? `没有自动接管：${x.blocked}。` : '正在接管…';
    $('#sb-go').disabled = !x.synced;
  };
  draw(info);
  const timer = setInterval(async () => {
    if (!$('#sb')) return clearInterval(timer);
    try {
      const r = await fetch('/api/me', { credentials: 'same-origin' });
      if (r.status === 503) { const d = await r.json(); if (d.standby && $('#sb')) draw(d.standby); return; }
      clearInterval(timer); boot();
    } catch (e) {}
  }, 3000);
  $('#sb').onsubmit = async (e) => {
    e.preventDefault();
    try { await busy($('#sb-go'), () => api('POST', '/api/cluster/promote', { password: $('#sb-pw').value })); clearInterval(timer); toast('已接管'); boot(); }
    catch (err) { toast(err.message, 'error'); }
  };
}
function showLogin() {
  S.me = null; setRefresh(null);
  layers.slice().forEach(l => l.close());
  GB.toggleAI(false); $('#fab')?.remove();
  $('#app').innerHTML = `<div class="login"><form class="login-box" id="lf">
      <div class="appicon">${APPICON(58)}</div>
      <h1>登录 GBackup</h1>
      <p>管理你的服务器备份和云盘</p>
      <div class="pw"><input class="inp" type="password" id="pw" placeholder="管理员密码" autocomplete="current-password" autofocus><button class="go" id="lb" type="submit" disabled aria-label="登录">${icon('right', 18, '', 2.4)}</button></div>
    </form></div>`;
  const pw = $('#pw'), lb = $('#lb');
  pw.focus();
  pw.oninput = () => lb.disabled = !pw.value;
  $('#lf').onsubmit = async (e) => {
    e.preventDefault();
    if (!pw.value) return;
    lb.disabled = true; lb.innerHTML = '<span class="spin" style="border-color:rgba(255,255,255,.4);border-top-color:#fff"></span>';
    try { await api('POST', '/api/login', { password: pw.value }); await boot(); }
    catch (err) {
      lb.innerHTML = icon('right', 18, '', 2.4); lb.disabled = false;
      toast(err.message, 'error');
      const f = $('.pw'); f.classList.remove('shake'); void f.offsetWidth; f.classList.add('shake'); pw.select();
    }
  };
}

// ================= overview =================
function greet() { const h = new Date().getHours(); return h < 6 ? '夜深了' : h < 12 ? '早上好' : h < 14 ? '中午好' : h < 18 ? '下午好' : '晚上好'; }
function storageCard(s, compact) {
  if (!s) return `<div class="card storage-card"><div class="sk" style="width:40%;height:34px"></div><div class="sk" style="height:26px;margin:18px 0 14px"></div><div class="sk" style="width:60%"></div></div>`;
  if (!s.configured) return `<div class="card storage-card"><div class="row" style="gap:16px">${tileIcon('cloud_warn', 'orange', 'bi', 24)}<div class="grow"><div style="font-weight:600;font-size:var(--fs-lg)">还没有连接 Google Drive</div><div class="muted small">上传服务账号密钥并选择共享云端硬盘后，就能在这里看到空间使用情况。</div></div><a class="btn pri" href="#/settings">去连接</a></div></div>`;
  const { base, segs } = storageSegments(s);
  const big = bytes(s.total > 0 ? s.used : s.backup).split(' ');
  return `<div class="card storage-card">
    <div class="row" style="align-items:flex-start">
      <div class="grow">
        <div class="small muted" style="font-weight:500">${s.scope === 'shared_drive' ? '共享云端硬盘' + (s.drive_name ? ' · ' + esc(s.drive_name) : '') : s.scope === 'local' ? '本地测试目录' : 'Google Drive'}</div>
        <div class="top" style="margin-top:6px"><span class="big">${big[0]}<span style="font-size:var(--fs-xl);margin-left:4px">${big[1]}</span></span><span class="of">${s.total > 0 ? `已使用，共 ${bytes(s.total)}` : '备份占用'}</span></div>
      </div>
      ${compact ? `<a class="btn sm" href="#/drive">管理${icon('right', 13, '', 2.2)}</a>` : `<button class="btn sm" id="st-refresh">${icon('refresh', 13)}刷新</button>`}
    </div>
    <div class="sbar">${segs.map(g => `<i title="${esc(g.name)} · ${bytes(g.bytes)}" style="width:${Math.max(.6, g.bytes / base * 100)}%;background:${g.color}"></i>`).join('')}</div>
    <div class="legend">${segs.map(g => `<span><i style="background:${g.color}"></i>${esc(g.name)} <b>${bytes(g.bytes)}</b></span>`).join('')}${s.total > 0 ? `<span><i style="background:var(--fill)"></i>可用 <b>${bytes(s.free || (s.total - s.used))}</b></span>` : ''}${!segs.length ? '<span>还没有备份文件</span>' : ''}</div>
    ${s.total > 0 ? '' : `<div class="xs faint" style="margin-top:10px">${s.scope === 'shared_drive' ? '共享云端硬盘使用 Workspace 组织的共享存储池，没有单独的容量上限。' : ''}</div>`}
    ${s.error ? `<div class="note err" style="margin-top:12px">${icon('alert', 15)}<div>${esc(s.error)}</div></div>` : ''}
  </div>`;
}
function ringCard(rate) {
  const r = 44, c = 2 * Math.PI * r, v = rate === null ? 0 : rate;
  return `<div class="card ring-card"><div class="ring-wrap"><svg width="112" height="112" viewBox="0 0 112 112"><circle cx="56" cy="56" r="${r}" fill="none" stroke="var(--green-soft)" stroke-width="12"/><circle id="ring-arc" cx="56" cy="56" r="${r}" fill="none" stroke="var(--green)" stroke-width="12" stroke-linecap="round" stroke-dasharray="${c}" stroke-dashoffset="${c}" data-off="${c * (1 - v / 100)}" transform="rotate(-90 56 56)"/></svg>
    <div class="rv"><span class="rn">${rate === null ? '—' : `${rate.toFixed(rate >= 99.95 ? 0 : 1)}<small>%</small>`}</span></div></div><div class="rt"><div class="rk">30 天备份成功率</div><div class="rs">${rate === null ? '还没有运行记录' : rate >= 99.95 ? '全部成功' : rate >= 95 ? '整体正常' : '需要关注'}</div></div></div>`;
}

async function pageOverview(el) {
  let first = true, lastSig = '';
  const draw = (ov, silent = false) => {
    const sig = JSON.stringify(ov);
    if (silent && sig === lastSig) return;
    lastSig = sig;
    updateTop(ov);
    const mx = ov.matrix || [];
    const failing = mx.filter(j => j.last_status === 'failed');
    const offline = ov.agents.total - ov.agents.online;
    const rate = ov.success_rate < 0 ? null : ov.success_rate;
    const days = ov.chart.map(d => d.date);
    const b7 = bytes(ov.bytes7d).split(' ');
    let banner = '';
    if (!ov.drive_configured) banner = `<div class="banner">${tileIcon('cloud', 'blue', 'bi', 24)}<div><h4>连接你的 Google Workspace</h4><p>上传服务账号密钥并选择共享云端硬盘，只需几分钟。</p></div><a class="btn pri" href="#/settings">开始</a></div>`;
    else if (!ov.agents.total) banner = `<div class="banner">${tileIcon('server', 'green', 'bi', 24)}<div><h4>添加第一台服务器</h4><p>在服务器上运行一行命令安装 Agent，它会自动出现在这里。</p></div><button class="btn pri" onclick="GB.addAgent()">添加</button></div>`;
    else if (failing.length) banner = `<div class="banner">${tileIcon('alert', 'red', 'bi', 24)}<div><h4>${failing.length} 个任务最近一次备份失败</h4><p>${failing.slice(0, 3).map(j => esc(j.name)).join('、')}${failing.length > 3 ? ' 等' : ''}</p></div><button class="btn" onclick="GB.askAI('最近有备份失败了，帮我分析原因并给出修复办法。')">${icon('sparkle', 15)}让助手看看</button></div>`;
    el.innerHTML = `<div class="page${silent ? ' no-anim' : ''}">
      <div class="ph"><div><h1>${greet()}</h1><div class="sub">${new Date().toLocaleDateString('zh-CN', { month: 'long', day: 'numeric', weekday: 'long' })}${ov.runs24h.running ? ` · <span style="color:var(--blue)">${ov.runs24h.running} 个任务运行中</span>` : ''}</div></div>
        <div class="acts"><button class="btn" onclick="GB.addAgent()">${icon('plus', 15, '', 2.2)}服务器</button><button class="btn pri" onclick="GB.editJob()">${icon('plus', 15, '', 2.2)}备份任务</button></div></div>
      ${banner}
      <div class="hero"><div id="ov-storage">${storageCard(S.storage, true)}</div>${ringCard(rate)}</div>
      <div class="grid g3" style="margin-top:16px">
        <div class="card pad stat"><div class="k">${tileIcon('server', 'green', 'ic', 18)}服务器</div><div class="v">${ov.agents.online}<small>/ ${ov.agents.total} 在线</small></div><div class="f">${ov.agents.total ? (offline ? `<span class="bad">${offline} 台离线</span>` : '全部在线') : '还没有添加'}</div></div>
        <div class="card pad stat"><div class="k">${tileIcon('activity', 'blue', 'ic', 18)}24 小时备份</div><div class="v">${ov.runs24h.success + ov.runs24h.failed}<small>次</small></div><div class="f">成功 ${ov.runs24h.success} · <span class="${ov.runs24h.failed ? 'bad' : ''}">失败 ${ov.runs24h.failed}</span></div></div>
        <div class="card pad stat"><div class="k">${tileIcon('cloudup', 'purple', 'ic', 18)}近 7 天上传</div><div class="v">${b7[0]}<small>${b7[1]}</small></div><div class="f">${ov.jobs.enabled} 个任务按计划运行</div></div>
      </div>
      <div class="sec-t"><h2>任务健康度</h2><span class="aside">最近 14 天</span><div class="r hide-m legend"><span><i style="background:var(--green)"></i>成功</span><span><i style="background:var(--red)"></i>失败</span><span><i style="background:var(--fill)"></i>未运行</span></div></div>
      ${mx.length ? `<div class="card" style="padding:8px 0"><table class="matrix" id="mx">
        ${mx.map(j => `<tr>
          <td class="nm"><a href="#/jobs/${j.id}"><div class="t ell">${esc(j.name)}${j.enabled ? '' : ' <span class="pill orange">已暂停</span>'}</div><div class="s ell">${esc(j.agent_name)}</div></a></td>
          <td><div class="cells">${j.days.map((s, i) => `<span class="cell ${s} ${i === 13 ? 'today' : ''}" data-j="${esc(j.name)}" data-d="${days[i]}" data-s="${s}"></span>`).join('')}</div></td>
          <td class="end">${j.active ? st(j.active) : `<div class="t">${j.last_size ? bytes(j.last_size) : '—'}</div><div class="s">${valid(j.last_run) ? ago(j.last_run) : '从未运行'}</div>`}</td></tr>`).join('')}
      </table></div>` : `<div class="card empty"><div class="art">${ficon('archive', 28)}</div><h4>还没有备份任务</h4><p>选一台服务器，勾选要备份的目录或数据库，设定计划即可。</p><button class="btn pri" onclick="GB.editJob()">新建任务</button></div>`}
      <div class="grid gmain" style="margin-top:0">
        <div><div class="sec-t"><h2>最近运行</h2><div class="r"><a class="link" href="#/runs">全部</a></div></div>
          ${ov.recent.length ? `<div class="list">${ov.recent.slice(0, 6).map(runRow).join('')}</div>` : `<div class="card empty mini"><p>还没有运行记录</p></div>`}</div>
        <div><div class="sec-t"><h2>接下来</h2></div>
          ${ov.upcoming.length ? `<div class="list">${ov.upcoming.map(j => `<div class="li go" onclick="GB.go('#/jobs/${j.id}')"><div><div class="tl-time">${hm(j.next_run)}</div><div class="tl-day">${dayLabel(j.next_run)}</div></div><div class="grow"><div class="t ell">${esc(j.name)}</div><div class="s ell">${esc(j.agent_name)}</div></div><span class="xs faint">${until(j.next_run)}</span></div>`).join('')}</div>` : `<div class="card empty mini"><p>没有定时计划中的任务</p></div>`}</div>
      </div>
    </div>`;
    if (silent) { const a = $('#ring-arc'); if (a) a.style.strokeDashoffset = a.dataset.off; }
    else requestAnimationFrame(() => { const a = $('#ring-arc'); if (a) setTimeout(() => a.style.strokeDashoffset = a.dataset.off, first ? 120 : 0); first = false; });
    bindMatrixTip();
  };
  draw(await GET('/api/overview'));
  if (!S.storage) loadStorage().then(() => { const b = $('#ov-storage'); if (b) b.innerHTML = storageCard(S.storage, true); });
  setRefresh(async () => { try { const ov = await GET('/api/overview'); if (here() === '/' && !layers.length) draw(ov, true); } catch (e) {} }, 10000, el);
}
function bindMatrixTip() {
  const m = $('#mx'); if (!m) return;
  let tip = $('.tip'); if (!tip) { tip = document.createElement('div'); tip.className = 'tip'; tip.style.display = 'none'; document.body.appendChild(tip); }
  m.addEventListener('mousemove', (e) => {
    const c = e.target.closest('.cell');
    if (!c) { tip.style.display = 'none'; return; }
    const d = new Date(c.dataset.d);
    tip.innerHTML = `<b>${esc(c.dataset.j)}</b> · ${d.getMonth() + 1}月${d.getDate()}日<br><span class="muted">${{ success: '全部成功', failed: '失败', mixed: '有成功也有失败', '': '没有运行' }[c.dataset.s]}</span>`;
    const r = c.getBoundingClientRect();
    tip.style.left = (r.left + r.width / 2) + 'px'; tip.style.top = r.top + 'px'; tip.style.display = 'block';
  });
  m.addEventListener('mouseleave', () => tip.style.display = 'none');
}

function runRow(r) {
  const sub = r.status === 'failed' ? `<span style="color:var(--red)">${esc(r.error)}</span>` : r.status === 'running' ? (PHASE[r.phase] || '运行中') + (r.bytes ? ' · ' + bytes(r.bytes) : '') : `${esc(r.agent_name || '')} · ${r.trigger === 'manual' ? '手动' : '定时'}`;
  return `<div class="li go ind" onclick="GB.showRun('${r.id}')">${stIcon(r.status)}<div class="grow"><div class="t ell">${r.type === 'restore' ? '还原 · ' : ''}${esc(r.job_name || '已删除的任务')}</div><div class="s ell">${sub}</div></div>
    <div class="end"><div style="text-align:right"><div class="small num">${r.size ? bytes(r.size) : r.bytes ? bytes(r.bytes) : ''}</div><div class="xs faint">${ago(r.created)}</div></div>${icon('right', 15, 'chev', 2.2)}</div></div>`;
}

// ================= cloud drive =================
const DV = {
  picks: new Set(), multi: false, anchor: null, cursor: null, flip: false, // flip: the other way round than usual
  get sel() { return this.picks.size === 1 ? [...this.picks][0] : null; },
  set sel(path) { this.picks = new Set(path ? [path] : []); this.anchor = path; },
  path: '', view: 'grid', sort: 'name', q: '', entries: [], pendingSel: null, loading: false, cache: {}, syncing: 0, scope: 'all', hits: null, total: 0, findErr: '', finding: false, reveal: null };
try {
  DV.view = localStorage.getItem('gb-view') || 'grid';
  const [by, flip] = (localStorage.getItem('gb-sort') || '').split(':');
  if (['name', 'date', 'size'].includes(by)) { DV.sort = by; DV.flip = flip === '1'; }
} catch (e) {}
function setDriveSync(delta) {
  DV.syncing = Math.max(0, DV.syncing + delta);
  const el = $('#dv-sync');
  if (el) el.style.display = DV.syncing > 0 ? 'inline-flex' : 'none';
}
function entriesSig(list) {
  return JSON.stringify((list || []).map(x => [x.path, x.size, x.mtime, x.dir, x.label || '', !!x._syncing]));
}

// mtime in the URL: previews are cached for an hour, and an overwritten file must not show its old picture
const previewUrl = (e) => `/api/drive/preview?path=${encodeURIComponent(e.path)}&v=${encodeURIComponent(e.mtime || '')}`;
// The panel shrinks pictures for the file list; the originals are only loaded to look at them.
const thumbUrl = (e) => previewUrl(e).replace('/preview?', '/thumb?');
// Phones call every photo taken from the file picker "image.jpg", so a second one would replace the first.
function uploadName(f, used) {
  const ext = (f.name.match(/\.\w+$/) || [''])[0];
  let base = f.name.slice(0, f.name.length - ext.length);
  if (/^(image|photo|picture|video|capturedimage|capturedvideo)$/i.test(base)) {
    const d = new Date(), p = (n) => String(n).padStart(2, '0');
    base = `${/^video\//.test(f.type) ? 'VID' : 'IMG'}_${d.getFullYear()}${p(d.getMonth() + 1)}${p(d.getDate())}_${p(d.getHours())}${p(d.getMinutes())}${p(d.getSeconds())}`;
  }
  let name = base + ext;
  for (let i = 2; used.has(name.toLowerCase()); i++) name = `${base}_${i}${ext}`;
  used.add(name.toLowerCase());
  return name;
}

// ---------- uploads ----------
// The running upload lives outside the page, so its progress survives browsing to other folders.
let UP = null;
const UPQ = []; // [items, options] of uploads that wait for their turn
const queued = () => UPQ.reduce((n, [items]) => n + items.length, 0);
const UP_CHUNK = 16 * 1024 * 1024;
const joinPath = (...parts) => parts.filter(Boolean).join('/');
window.addEventListener('beforeunload', (e) => { if (UP || DL) e.preventDefault(); });

// Bytes per second over the last few seconds. marks: [time, bytes], oldest first.
function speedOf(marks, n) {
  const now = Date.now();
  marks.push([now, n]);
  while (marks.length > 2 && now - marks[0][0] > 6000) marks.shift();
  const [t0, n0] = marks[0];
  return now > t0 ? Math.max(0, n - n0) / (now - t0) * 1000 : 0;
}
function timeLeft(rest, speed) {
  if (!(speed > 0) || rest <= 0) return '';
  const s = Math.ceil(rest / speed);
  if (s < 60) return ` · 剩 ${s} 秒`;
  const m = Math.ceil(s / 60);
  if (m < 60) return ` · 剩 ${m} 分钟`;
  return m < 2880 ? ` · 剩 ${Math.floor(m / 60)} 小时${m % 60 ? ` ${m % 60} 分` : ''}` : ` · 剩 ${Math.round(m / 1440)} 天`;
}
const upSent = (up) => { let n = up.sent; up.live.forEach(v => n += v); return n; };
// By the clock, not by progress events: those stop coming when the line stalls.
setInterval(() => { if (UP) { UP.speed = speedOf(UP.marks ||= [], upSent(UP)); drawUpProgress(); } }, 500);

function drawUpbar() {
  const bar = $('#dv-upbar'); if (!bar) return;
  if (!UP) { bar.innerHTML = ''; return; }
  bar.innerHTML = `<div class="upbar"><span class="spin"></span><div class="up-i"><div class="ell small" style="font-weight:600" id="up-t"></div><div class="xs muted ell num" id="up-m"></div></div><div class="ub"><i id="up-p" style="width:0%"></i></div><span class="small num" id="up-pct" style="width:42px;text-align:right"></span><button class="iconbtn sm" id="up-x" title="取消上传" aria-label="取消上传">${icon('x', 14, '', 2.2)}</button></div>`;
  $('#up-x').onclick = () => { if (!UP) return; UPQ.length = 0; UP.cancelled = true; UP.xhrs.forEach(x => x.abort()); drawUpProgress(); };
  drawUpProgress();
}
function drawUpProgress() {
  const t = $('#up-t'); if (!t || !UP) return;
  const sent = upSent(UP), pct = UP.total > 0 ? Math.min(99, Math.round(sent / UP.total * 100)) : 0;
  t.textContent = UP.cancelled ? '正在取消…' : UP.preparing ? '正在创建文件夹…' : `正在上传 (${Math.min(UP.finished + 1, UP.count)}/${UP.count})：${UP.current}`;
  const speed = UP.speed || 0;
  const pace = UP.cancelled || UP.preparing || UP.retrying ? '' : UP.total > 0 && sent >= UP.total ? '正在存入云盘… · ' : speed > 0 ? `${bytes(speed)}/s · ` : '';
  $('#up-m').textContent = `${pace}${bytes(sent)} / ${bytes(UP.total)}${pace && !UP.failed.length ? timeLeft(UP.total - sent, speed) : ''}${UP.failed.length ? ` · ${UP.failed.length} 个失败` : ''}${queued() ? ` · 另有 ${queued()} 个排队` : ''}${UP.retrying ? ' · 网络不稳，正在重试…' : ''}`;
  $('#up-p').style.width = pct + '%';
  $('#up-pct').textContent = pct + '%';
}

// Read into memory before sending: camera apps may still rewrite or remove a fresh photo, which
// would break the request halfway with nothing but a generic network error.
async function readBlob(blob, folder) {
  try { return new Blob([await blob.arrayBuffer()]); }
  catch (e) { throw new Error(folder ? '读取失败，文件可能被占用、移动或删除了' : '读取失败，请先用相机拍好，再从相册选择上传'); }
}
function sendBlob(up, url, blob, onProg) {
  return new Promise((resolve, reject) => {
    if (up.cancelled) return reject(new Error('已取消'));
    const xhr = new XMLHttpRequest();
    xhr.open('POST', url);
    xhr.withCredentials = true;
    xhr.upload.onprogress = (ev) => { if (ev.lengthComputable) onProg(ev.loaded); };
    xhr.onload = () => {
      if (xhr.status >= 200 && xhr.status < 300) { let d = null; try { d = JSON.parse(xhr.responseText); } catch (e) {} return resolve(d); }
      if (xhr.status === 401) { up.stop = true; showLogin(); return reject(new Error('请先登录')); }
      if (xhr.status === 413) return reject(new Error('分片超过网关请求大小限制'));
      let msg = `上传失败（${xhr.status}）`;
      try { msg = JSON.parse(xhr.responseText).error || msg; } catch (e) {}
      reject(Object.assign(new Error(msg), { network: flakyStatus(xhr.status) }));
    };
    xhr.onerror = () => reject(Object.assign(new Error('网络中断，上传失败'), { network: true }));
    xhr.onabort = () => reject(new Error('已取消'));
    xhr.onloadend = () => up.xhrs.delete(xhr);
    up.xhrs.add(xhr);
    xhr.send(blob);
  });
}
// Answers from a proxy on the way or a panel that is just restarting; the request may work next time.
const flakyStatus = (c) => c === 408 || c === 429 || (c >= 502 && c <= 504) || (c >= 520 && c <= 530);
const RETRY_WAITS = [1, 2, 4, 8, 15, 30, 30];
// Waits before the next attempt, or less when the network comes back or stopped() turns true.
async function retryPause(n, stopped) {
  const until = Date.now() + RETRY_WAITS[n] * 1000;
  let back = false;
  const on = () => { back = true; };
  window.addEventListener('online', on);
  while (Date.now() < until && !back && !stopped()) await new Promise(r => setTimeout(r, 250));
  window.removeEventListener('online', on);
}
// All files of an upload share these requests, so one that is left alone gets the whole line.
// Browsers open 6 connections to a server without HTTP/2; one stays free for the rest of the page.
const UP_REQUESTS = 5;
async function withSlot(up, fn) {
  if (up.busy >= UP_REQUESTS) await new Promise(r => up.waiting.push(r)); // takes over the slot
  else up.busy++;
  try { return await fn(); }
  finally { const next = up.waiting.shift(); if (next) next(); else up.busy--; }
}
// Every upload request is safe to repeat: whole files are only stored when complete, and the panel
// recognizes a chunk it already has.
async function withRetry(up, send) {
  for (let n = 0; ; n++) {
    try { return await send(); }
    catch (e) {
      if (!e.network || n >= RETRY_WAITS.length || up.cancelled || up.stop) throw e;
      up.retrying++; drawUpProgress();
      await retryPause(n, () => up.cancelled || up.stop);
      up.retrying--; drawUpProgress();
      if (up.cancelled) throw new Error('已取消');
    }
  }
}
async function sendItem(up, { file: f, dir, name }, folder, onProg) {
  if (f.size <= UP_CHUNK) {
    const blob = await readBlob(f, folder);
    return withRetry(up, () => sendBlob(up, `/api/drive/upload?path=${encodeURIComponent(dir)}&name=${encodeURIComponent(name)}`, blob, onProg));
  }
  const init = await api('POST', '/api/drive/upload/init', { path: dir, name });
  const step = init.chunk_size || UP_CHUNK, url = `/api/drive/upload/${encodeURIComponent(init.id)}`;
  const live = new Map(); // offset -> bytes sent, finished chunks included
  let next = 0, failed = null;
  const prog = (off, n) => { live.set(off, n); let t = 0; live.forEach(v => t += v); onProg(t); };
  // A few chunks at once keep the line busy while others wait for an answer. None may run further
  // than that ahead of the oldest open one, because the panel has to keep everything after a gap.
  const open = new Set();
  const lane = async () => {
    while (next < f.size && !failed) {
      if (open.size && next - Math.min(...open) >= step * 8) { await new Promise(r => setTimeout(r, 200)); continue; }
      const off = next, end = Math.min(f.size, off + step);
      next = end; open.add(off);
      try {
        await withSlot(up, async () => {
          if (failed) throw failed;
          const blob = await readBlob(f.slice(off, end), folder);
          await withRetry(up, () => { if (failed) throw failed; return sendBlob(up, `${url}/chunk?offset=${off}`, blob, (n) => prog(off, Math.min(n, end - off))); });
        });
        prog(off, end - off);
      } catch (e) { failed ||= e; }
      open.delete(off);
    }
  };
  try {
    await Promise.all(Array.from({ length: 3 }, lane));
    if (failed) throw failed;
    // The panel answers "pending" while Drive is still busy storing the file.
    while ((await withRetry(up, () => callOnce('POST', `${url}/finish?size=${f.size}`))).pending) if (up.cancelled) throw new Error('已取消');
  } catch (err) {
    api('DELETE', url).catch(() => {});
    throw err;
  }
}
async function callOnce(method, url) {
  let r;
  try { r = await fetch(url, { method, credentials: 'same-origin' }); }
  catch (e) { throw Object.assign(new Error('网络中断，上传失败'), { network: true }); }
  const d = await r.json().catch(() => null);
  if (r.ok && d) return d;
  throw Object.assign(new Error((d && d.error) || `上传失败（${r.status}）`), { network: r.ok || flakyStatus(r.status) });
}

// ---------- downloads ----------
// Large files are fetched over several connections and written straight to disk, and a broken
// connection continues where it stopped. That needs a file picker with write access (Chrome and
// Edge on a computer, over HTTPS); everything else is left to the browser, which can resume too.
let DL = null;
const DL_MIN = 32 * 1024 * 1024, DL_LANES = 4;
const driveDl = (path) => '/api/drive/download?path=' + encodeURIComponent(path);
const snapDl = (id, name) => `/api/jobs/${id}/snapshots/${encodeURIComponent(name)}/download`;

function drawDl() {
  let el = $('#dlbar');
  if (!DL) { el?.remove(); return; }
  if (!el) {
    el = document.createElement('div');
    el.id = 'dlbar'; el.className = 'upbar';
    el.innerHTML = `<span class="spin"></span><div class="dl-t"><div class="ell small" style="font-weight:600">${esc(DL.name)}</div><div class="xs muted ell num" id="dl-m"></div></div><div class="ub"><i id="dl-p" style="width:0%"></i></div><button class="iconbtn sm" id="dl-x" title="取消下载" aria-label="取消下载">${icon('x', 14, '', 2.2)}</button>`;
    document.body.appendChild(el);
    $('#dl-x').onclick = () => { if (DL) { DL.cancelled = true; DL.ctl.abort(); } };
  }
  const speed = speedOf(DL.marks, DL.got);
  $('#dl-m').textContent = DL.saving ? '正在保存…' : `${!DL.retrying && speed > 0 ? `${bytes(speed)}/s · ` : ''}${bytes(DL.got)} / ${bytes(DL.size)}${DL.retrying ? ' · 网络不稳，正在续传…' : timeLeft(DL.size - DL.got, speed)}`;
  $('#dl-p').style.width = (DL.size ? Math.min(100, DL.got / DL.size * 100) : 0) + '%';
}

async function download(url, name, size) {
  const plain = () => { window.location.href = url; };
  if (!window.showSaveFilePicker || !(size >= DL_MIN)) return plain();
  if (DL) return toast('已有大文件正在下载，请等它完成', 'error');
  let handle;
  try { handle = await window.showSaveFilePicker({ suggestedName: name }); }
  catch (e) { return e.name === 'AbortError' ? undefined : plain(); }
  if (DL) return toast('已有大文件正在下载，请等它完成', 'error');
  const dl = DL = { name, size, got: 0, marks: [], retrying: 0, cancelled: false, saving: false, ctl: new AbortController() };
  const timer = setInterval(drawDl, 400);
  drawDl();
  let out = null, tag = null, next = 0, failed = null;
  const dead = () => dl.cancelled || !!failed;
  const sameFile = (t) => { t = (t || '').replace(/^W\//, ''); if (tag === null) tag = t; else if (t !== tag) throw new Error('文件在下载期间被修改了，请重新下载'); };
  const check = async (r, want) => {
    if (r.status === want) return;
    if (r.status === 401) { showLogin(); throw new Error('请先登录'); }
    const d = await r.json().catch(() => null);
    throw Object.assign(new Error((d && d.error) || (r.ok ? '服务器不支持分段下载' : `下载失败（${r.status}）`)), { retry: flakyStatus(r.status) });
  };
  // Runs one step until it works. Any progress resets the number of attempts.
  const persist = async (step, progress = () => 0) => {
    for (let n = 0, last = progress(); ; n++) {
      try { return await step(); }
      catch (e) {
        if (dead()) throw e;
        const at = progress();
        if (at > last) { n = 0; last = at; }
        // fetch reports a lost connection as a TypeError
        if (!(e.retry || e instanceof TypeError) || n >= RETRY_WAITS.length) throw e;
        dl.retrying++;
        await retryPause(n, dead);
        dl.retrying--;
        if (dead()) throw e;
      }
    }
  };
  const opt = (h) => ({ headers: h, credentials: 'same-origin', cache: 'no-store', signal: dl.ctl.signal });
  try {
    out = await handle.createWritable();
    dl.size = await persist(async () => { // one byte, to learn the size; proxies may drop it from HEAD
      const r = await fetch(url, opt({ Range: 'bytes=0-0' }));
      if (r.status === 200) { r.body?.cancel(); throw new Error('服务器不支持分段下载'); }
      await check(r, 206);
      sameFile(r.headers.get('ETag'));
      await r.arrayBuffer();
      const n = +(r.headers.get('Content-Range') || '').split('/')[1];
      if (!n) throw new Error('服务器不支持分段下载');
      return n;
    });
    const piece = Math.min(64 * 1024 * 1024, Math.max(8 * 1024 * 1024, Math.ceil(dl.size / DL_LANES)));
    const lane = async () => {
      while (next < dl.size && !dead()) {
        let pos = next;
        const end = next = Math.min(dl.size, next + piece);
        await persist(async () => {
          // a line that is up but silent would otherwise hang forever
          const ctl = new AbortController(), stop = () => ctl.abort();
          dl.ctl.signal.addEventListener('abort', stop);
          let stalled = false, seen = Date.now();
          const guard = setInterval(() => { if (Date.now() - seen > 60000) { stalled = true; stop(); } }, 5000);
          try {
            const r = await fetch(url, { ...opt({ Range: `bytes=${pos}-${end - 1}` }), signal: ctl.signal });
            await check(r, 206);
            sameFile(r.headers.get('ETag'));
            if (!(r.headers.get('Content-Range') || '').startsWith(`bytes ${pos}-${end - 1}/`)) throw new Error('服务器返回了错误的分段');
            const rd = r.body.getReader();
            while (pos < end) {
              const { done, value } = await rd.read();
              if (done) throw Object.assign(new Error('连接中断'), { retry: true });
              seen = Date.now();
              try { await out.write({ type: 'write', position: pos, data: value }); }
              catch (e) { throw new Error(e.name === 'QuotaExceededError' ? '磁盘空间不足' : '写入文件失败：' + e.message); }
              pos += value.length; dl.got += value.length;
              seen = Date.now();
            }
          } catch (e) {
            if (stalled) throw Object.assign(new Error('连接长时间没有数据'), { retry: true });
            throw e;
          } finally { clearInterval(guard); dl.ctl.signal.removeEventListener('abort', stop); }
        }, () => pos);
      }
    };
    await Promise.all(Array.from({ length: DL_LANES }, () => lane().catch(e => { failed ||= e; dl.ctl.abort(); })));
    if (failed) throw failed;
    if (dl.cancelled) throw new Error('已取消');
    if (dl.got !== dl.size) throw new Error('文件没有下载完整');
    dl.saving = true; drawDl();
    await out.close(); // only now does the file appear under its name
    out = null;
    toast(`已下载 ${name}`);
  } catch (e) {
    if (out) await out.abort().catch(() => {});
    if (dl.cancelled) toast('已取消下载', 'info'); else toast(`${name}：${e instanceof TypeError ? '网络中断，下载失败' : e.message}`, 'error');
  } finally { clearInterval(timer); DL = null; drawDl(); }
}
// Links keep their address, so "copy link" and middle clicks work as usual.
const dlAttrs = (url, name, size) => `href="${esc(url)}" data-dl="${esc(name)}" data-size="${+size || 0}"`;
document.addEventListener('click', (e) => {
  const a = e.target.closest('a[data-dl]');
  if (!a || e.ctrlKey || e.metaKey || e.shiftKey || e.button) return;
  e.preventDefault();
  download(a.getAttribute('href'), a.dataset.dl, +a.dataset.size);
});

// Files that need no chunks travel together: one request and one trip to Drive for up to 100 of them.
const BATCH_FILES = 100, BATCH_BYTES = 16 * 1024 * 1024;
// Units under way at once, and how many of them may be large files, which take the panel more memory.
const UP_UNITS = 4, UP_LARGE = 3;
// The panel unpacks batches to its disk, where a name can have 255 bytes; Drive takes longer ones.
const batchable = (p) => !p.includes('\\') && p.split('/').every(x => x === x.trim() && x !== '.' && x !== '..' && new TextEncoder().encode(x).length <= 240);
// Files to send on their own, the largest first so that none is left over at the end, and batches.
function uploadUnits(items) {
  const single = [], small = [], medium = [];
  for (const it of items) {
    if (items.length === 1 || it.file.size > UP_CHUNK || !batchable(joinPath(it.dir, it.name))) single.push(it);
    else (it.file.size > 1024 * 1024 ? medium : small).push(it);
  }
  // Small files get batches of their own, or every larger one in between would cut a batch short.
  // A few files are split into smaller batches, so that every worker has something to send.
  const pack = (list) => {
    const total = list.reduce((n, it) => n + it.file.size, 0), out = [];
    const maxFiles = Math.min(BATCH_FILES, Math.max(25, Math.ceil(list.length / UP_UNITS)));
    const maxBytes = Math.min(BATCH_BYTES, Math.max(BATCH_BYTES / 4, total / UP_UNITS / 2));
    let cur = null, size = 0;
    for (const it of list) {
      if (!cur || cur.length >= maxFiles || size + it.file.size > maxBytes) { out.push(cur = []); size = 0; }
      cur.push(it); size += it.file.size;
    }
    return out;
  };
  const batches = [...pack(medium), ...pack(small)];
  return { single: single.sort((a, b) => b.file.size - a.file.size), batches };
}
// entries: [{path, blob}] or [{path, dir: true}], relative to dir.
// Resolves to {path: error} for the files that Drive refused.
async function sendBatch(up, dir, entries, onProg, onDone) {
  const head = new TextEncoder().encode(JSON.stringify(entries.map(e => e.dir ? { path: e.path, dir: true } : { path: e.path, size: e.blob.size })));
  const len = new Uint8Array(4);
  new DataView(len.buffer).setUint32(0, head.length);
  const body = new Blob([len, head, ...entries.filter(e => !e.dir).map(e => e.blob)]);
  const url = '/api/drive/batch/' + Array.from(crypto.getRandomValues(new Uint8Array(12)), b => b.toString(16).padStart(2, '0')).join('');
  try {
    let r = await withSlot(up, () => withRetry(up, () => sendBlob(up, url + '?path=' + encodeURIComponent(dir), body, (n) => onProg(Math.max(0, n - head.length - 4)))));
    while (r?.pending) {
      if (up.cancelled) throw new Error('已取消');
      onDone(r.done);
      r = await withRetry(up, () => callOnce('GET', url));
    }
    return r?.failed || {};
  } catch (e) {
    if (up.cancelled) api('DELETE', url).catch(() => {});
    throw e;
  }
}

// items: [{file, dir, name}]; dirs: folders to create first. `folder` marks a folder upload.
async function startUpload(items, { dir, dirs = [], folder = false, done }) {
  if (!items.length && !dirs.length) return;
  const opts = { dir, dirs, folder, done };
  if (UP) {
    UPQ.push([items, opts]);
    drawUpProgress();
    return toast(items.length ? `${items.length} 个文件已加入队列，会接着上传` : '已加入队列', 'info');
  }
  const inDir = (p) => dir ? p.slice(dir.length + 1) : p; // everything goes somewhere below dir
  const up = UP = { items, count: items.length, total: items.reduce((n, x) => n + x.file.size, 0), sent: 0, finished: 0, live: new Map(), xhrs: new Set(), busy: 0, waiting: [], retrying: 0, failed: [], current: '', preparing: dirs.length > 0, cancelled: false, stop: false };
  drawUpbar();
  let ok = 0, streak = 0, fatal = '';
  try {
    // One at a time and before any file: Drive allows two folders with the same name, so parallel
    // uploads that each create a missing parent would split the content between duplicates.
    const together = dirs.filter(batchable);
    if (together.length) await sendBatch(up, dir, together.map(path => ({ path: inDir(path), dir: true })), () => {}, () => {});
    for (const d of dirs) {
      if (up.cancelled) break;
      if (batchable(d)) continue;
      const i = d.lastIndexOf('/');
      await api('POST', '/api/drive/mkdir', { path: i < 0 ? '' : d.slice(0, i), name: d.slice(i + 1) });
    }
  } catch (e) { fatal = '创建文件夹失败：' + e.message; }
  up.preparing = false;
  const { single, batches } = uploadUnits(fatal ? [] : items);
  const many = items.length > 1; // failures of several files are listed together at the end
  let large = 0;
  const sendUnit = async (unit) => {
    const size = unit.reduce((n, it) => n + it.file.size, 0), entries = [], errs = new Map();
    let shown = 0;
    const show = (n) => { up.finished += n - shown; shown = n; drawUpProgress(); };
    up.live.set(unit, 0);
    drawUpProgress();
    for (const it of unit) {
      try { entries.push({ path: inDir(joinPath(it.dir, it.name)), blob: await readBlob(it.file, folder) }); }
      catch (e) { errs.set(it, e.message); }
    }
    try {
      const bad = entries.length ? await sendBatch(up, dir, entries, (n) => { up.live.set(unit, Math.min(n, size)); drawUpProgress(); }, (n) => show(Math.min(n, unit.length - 1))) : {};
      unit.forEach(it => { const m = bad[inDir(joinPath(it.dir, it.name))]; if (m) errs.set(it, m); });
      if (errs.size < unit.length) streak = 0;
    } catch (err) {
      unit.forEach(it => errs.has(it) || errs.set(it, err.message));
      streak += 3; // three batches in a row stop the upload
    }
    ok += unit.length - errs.size;
    if (!up.cancelled) {
      errs.forEach((error, it) => up.failed.push({ ...it, error }));
      if (streak >= 8) up.stop = true;
    }
    up.live.delete(unit);
    up.sent += size;
    show(unit.length);
  };
  const worker = async () => {
    while (!up.cancelled && !up.stop) {
      const it = large < UP_LARGE ? single.shift() : null;
      if (!it) {
        const unit = batches.shift();
        if (!unit) return; // large files that still wait are taken by the workers sending one now
        up.current = unit[0].name;
        await sendUnit(unit);
        continue;
      }
      large++;
      up.current = it.name;
      up.live.set(it, 0);
      drawUpProgress();
      try {
        await sendItem(up, it, folder, (n) => { up.live.set(it, Math.min(n, it.file.size)); drawUpProgress(); });
        ok++; streak = 0;
      } catch (err) {
        if (!up.cancelled) {
          up.failed.push({ ...it, error: err.message });
          if (++streak >= 8) up.stop = true; // the connection or Drive is down: don't grind through the rest
          if (!many) toast(`${it.name}：${err.message}`, 'error');
        }
      }
      large--;
      up.live.delete(it);
      up.sent += it.file.size;
      up.finished++;
      drawUpProgress();
    }
  };
  await Promise.all(Array.from({ length: UP_UNITS }, worker));
  if (!up.cancelled) [...single, ...batches.flat()].forEach(it => up.failed.push({ ...it, error: '未上传（前面连续失败，已停止）' }));
  if (up.stop) UPQ.splice(0).forEach(([rest]) => rest.forEach(it => up.failed.push({ ...it, error: '未上传（前面连续失败，已停止）' })));
  UP = null;
  drawUpbar();
  if (fatal) toast(fatal, 'error');
  else if (up.cancelled) toast(`已取消，${ok} 个文件已经上传`, 'info');
  else if (up.failed.length > 1 || many && up.failed.length) uploadFailures(up.failed, ok, { dir: commonDir([dir, ...up.failed.map(x => x.dir)]), folder, done });
  else if (ok || !items.length) toast(!items.length ? '文件夹已创建' : ok === 1 ? '文件已上传' : `已上传 ${ok} 个文件`);
  if (ok || dirs.length) {
    const inside = (p) => p === dir || !dir || p.startsWith(dir + '/');
    Object.keys(DV.cache).filter(inside).forEach(p => delete DV.cache[p]);
    if (inside(DV.path)) loadDir(true);
    loadStorage(true).then(() => done && done());
  }
  const next = UPQ.shift();
  if (next) startUpload(...next);
}
function commonDir(dirs) {
  let a = dirs[0].split('/');
  for (const d of dirs) { const b = d.split('/'); let i = 0; while (i < a.length && a[i] === b[i]) i++; a = a.slice(0, i); }
  return a.join('/');
}
function uploadFailures(failed, ok, opts) {
  const d = sheet({
    title: `${failed.length} 个文件没有上传`, sub: `已成功上传 ${ok} 个`,
    body: `<div style="max-height:320px;overflow:auto">${failed.slice(0, 200).map(x => `<div style="padding:7px 0"><div class="small" style="font-weight:600;word-break:break-all">${esc(joinPath(x.dir, x.name))}</div><div class="xs muted" style="word-break:break-word">${esc(x.error)}</div></div>`).join('')}${failed.length > 200 ? `<div class="xs muted">…另外 ${failed.length - 200} 个</div>` : ''}</div>`,
    foot: '<button class="btn gray" data-close>关闭</button><button class="btn pri" id="uf-re">重试这些文件</button>',
  });
  $('#uf-re', d.el).onclick = () => { d.close(); startUpload(failed.map(({ file, dir, name }) => ({ file, dir, name })), opts); };
}

// Dropped folders only come as FileSystemEntry trees. Entries must be taken from the event
// synchronously; walking them can wait. Paths are relative to the drop.
async function walkEntries(entries) {
  const out = { files: [], dirs: [], errors: 0 };
  const walk = async (en, dir) => {
    if (en.isFile) {
      try { out.files.push({ file: await new Promise((y, n) => en.file(y, n)), dir }); } catch (e) { out.errors++; }
      return;
    }
    const here = joinPath(dir, en.name), rd = en.createReader();
    out.dirs.push(here);
    try {
      for (;;) { // returns at most 100 entries per call
        const list = await new Promise((y, n) => rd.readEntries(y, n));
        if (!list.length) break;
        for (const c of list) await walk(c, here);
      }
    } catch (e) { out.errors++; }
  };
  for (const en of entries) await walk(en, '');
  return out;
}
// Same shape from <input webkitdirectory>, which leaves out empty folders.
function pickedFolder(fileList) {
  const files = [...fileList].map(file => ({ file, dir: file.webkitRelativePath.split('/').slice(0, -1).join('/') }));
  return { files, dirs: [...new Set(files.map(f => f.dir).filter(Boolean))], errors: 0 };
}
// Single files: asks first if the folder has files of these names.
async function addFiles(fileList, dir, done) {
  const files = [...(fileList || [])];
  if (!files.length) return;
  // Without the list the panel still keeps replaced files in the bin.
  const have = await GET('/api/drive/list?path=' + encodeURIComponent(dir)).then(r => r.entries, () => []);
  const used = new Set(); // names taken within this batch, or by files that are still on their way
  for (const [items] of [...(UP ? [[UP.items]] : []), ...UPQ]) items.forEach(it => { if (it.dir === dir) used.add(it.name.toLowerCase()); });
  let items = files.map(file => ({ file, dir, name: uploadName(file, used) }));
  const names = new Set(have.map(e => e.name)), folders = new Set(have.filter(e => e.dir).map(e => e.name));
  const clash = items.filter(it => names.has(it.name));
  if (clash.length) {
    const [answer] = await askTaken({ names: clash.map(it => it.name), upload: true });
    if (!answer) return;
    if (answer === 'skip') items = items.filter(it => !names.has(it.name));
    items.forEach(it => {
      if (!names.has(it.name) || answer === 'replace' && !folders.has(it.name)) return;
      it.name = freeName(new Set([...names, ...items.map(x => x.name)]), it.name);
    });
    if (!items.length) return toast('没有需要上传的文件', 'info');
  }
  return startUpload(items, { dir, done });
}
async function confirmFolderUpload({ files, dirs, errors }, dir, done) {
  if (!files.length && !dirs.length) return toast(errors ? '无法读取这个文件夹' : '没有可上传的文件', 'error');
  const tops = [...new Set([...dirs.map(d => d.split('/')[0]), ...files.filter(f => !f.dir).map(f => f.file.name)])];
  const have = new Set((DV.cache[dir]?.entries || []).map(e => e.name));
  const clash = tops.filter(n => have.has(n));
  const total = files.reduce((n, f) => n + f.file.size, 0);
  const notes = [`共 ${files.length} 个文件，${bytes(total)}，上传到「${esc(joinPath(S.storage?.root || 'GBackup', dir))}」。`];
  if (clash.length) notes.push(`<b>这里已经有「${esc(clash.slice(0, 3).join('」「'))}」${clash.length > 3 ? ` 等 ${clash.length} 项` : ''}</b>：内容会合并，同名的旧文件放进回收站，云端多出来的文件会保留。`);
  if (files.length > 500) notes.push('文件较多，小文件会打包上传，但 Google 对每秒新建的文件数有限制；不需要在线单独查看的话，压缩成一个 zip 再传最快。');
  if (errors) notes.push(`<b>有 ${errors} 个文件或文件夹无法读取，不会上传。</b>`);
  notes.push('上传期间请不要关闭或刷新这个页面。');
  if (!await confirmDlg({ title: tops.length === 1 ? `上传「${esc(tops[0])}」？` : `上传 ${tops.length} 个项目？`, body: notes.join('<br><br>'), ok: '开始上传' })) return;
  // creating a folder creates its parents too
  const parents = new Set(dirs.flatMap(d => d.split('/').map((_, i, a) => a.slice(0, i).join('/'))));
  const leaves = dirs.filter(d => !parents.has(d));
  return startUpload(files.map(f => ({ file: f.file, dir: joinPath(dir, f.dir), name: f.file.name })), { dir, dirs: leaves.map(d => joinPath(dir, d)), folder: true, done });
}

// ---------- search ----------
// "all" asks the panel, which knows every file; "here" only filters the open folder.
const searchingAll = () => DV.scope === 'all' && !!DV.q.trim() && !!$('#dv-find');
let findTimer = null, findSeq = 0;
function runSearch(delay = 300, fresh = false) {
  clearTimeout(findTimer);
  const n = ++findSeq, q = DV.q.trim();
  DV.findErr = '';
  DV.finding = searchingAll();
  if (!DV.finding) { DV.hits = null; drawFind(); drawFiles(true); return; }
  drawFind();
  if (!DV.hits) drawFiles(true);
  const ask = async (fresh) => {
    try {
      const r = await GET(`/api/drive/search?q=${encodeURIComponent(q)}${fresh ? '&fresh=1' : ''}`);
      if (n !== findSeq || !$('#dv-find')) return;
      const changed = !DV.hits || entriesSig(DV.hits) !== entriesSig(r.entries);
      DV.hits = r.entries; DV.total = r.total; DV.finding = r.stale && !fresh;
      if (changed) drawFiles(true);
      if (DV.finding) { drawFind(); return ask(true); } // shown at once, then checked against a new listing
    } catch (e) {
      if (n !== findSeq) return;
      DV.finding = false;
      if (!DV.hits) { DV.findErr = e.message; drawFiles(true); }
    }
    drawFind();
  };
  findTimer = setTimeout(() => ask(fresh), delay);
}
function drawFind() {
  const bar = $('#dv-find'); if (!bar) return;
  if (!DV.q.trim()) { bar.innerHTML = ''; return; }
  const all = DV.scope === 'all', n = all ? DV.total : sortedEntries().length;
  const msg = all && !DV.hits ? (DV.finding ? '正在搜索…' : '') : `找到 ${n} 项${all && DV.hits.length < n ? `，只显示最相关的 ${DV.hits.length} 项，可以加关键词缩小范围` : ''}`;
  bar.innerHTML = `<div class="find-bar"><div class="seg"><button data-s="all" class="${all ? 'on' : ''}">整个云盘</button><button data-s="here" class="${all ? '' : 'on'}">当前文件夹</button></div>${all && DV.finding ? '<span class="spin"></span>' : ''}<span class="small muted">${msg}</span></div>`;
  $$('[data-s]', bar).forEach(b => b.onclick = () => { if (DV.scope === b.dataset.s) return; DV.scope = b.dataset.s; DV.hits = null; runSearch(0); });
}
function clearSearch() {
  DV.q = '';
  const i = $('#dv-q'); if (i) i.value = '';
  runSearch(0);
}
const parentOf = (p) => p.split('/').slice(0, -1).join('/');
const placeOf = (p) => [S.storage?.root || 'GBackup', ...parentOf(p).split('/').filter(Boolean).map((seg, i, a) => (DV.crumbLabels || {})[a.slice(0, i + 1).join('/')] || seg)].join(' / ');
// Opens a folder, also from search results that show the folder which is open already.
function goFolder(path, sel = null) {
  DV.pendingSel = DV.reveal = sel;
  if (path !== DV.path) return go('#/drive' + (path ? '/' + encodeURIComponent(path) : ''));
  DV.sel = sel; DV.pendingSel = null;
  clearSearch();
}
function dropHit(path) {
  if (!DV.hits) return;
  const left = DV.hits.filter(x => x.path !== path && !x.path.startsWith(path + '/'));
  DV.total -= DV.hits.length - left.length;
  DV.hits = left;
  drawFind();
}

async function pageDrive(el, rawPath) {
  DV.path = rawPath ? decodeURIComponent(rawPath) : '';
  DV.sel = null; DV.multi = false; DV.q = ''; DV.hits = null; DV.finding = false; findSeq++; clearTimeout(findTimer);
  el.innerHTML = `<div class="page">
    <div class="ph"><div><h1>云盘</h1></div>
      <div class="acts dv-acts">
        <button class="btn" onclick="GB.askAI('帮我分析一下云盘空间：哪些服务器和任务占用最多，有没有可以优化的地方？')">${icon('sparkle', 15)}空间分析</button>
        <button class="btn" id="dv-mk">${icon('folder', 15)}新建文件夹</button>
        <button class="btn pri" id="dv-up">${icon('upload', 15)}上传文件</button>
        <button class="btn" id="dv-updir">${icon('upload', 15)}上传文件夹</button>
      </div></div>
    <div id="dv-storage">${storageCard(S.storage)}</div>
    <div class="drive-bar" style="margin-top:28px">
      <div class="crumbs" id="dv-crumbs"></div>
      <div class="drive-tools">
        <span class="sync-pill" id="dv-sync" style="display:${DV.syncing > 0 ? 'inline-flex' : 'none'}"><span class="spin"></span>同步中…</span>
        <div class="search dv-search">${icon('search', 15)}<input class="inp" id="dv-q" type="search" placeholder="搜索云盘" aria-label="搜索云盘" autocomplete="off"></div>
        <div class="seg" id="dv-sort"><button data-v="name">名称</button><button data-v="date">日期</button><button data-v="size">大小</button></div>
        <div class="seg" id="dv-view"><button data-v="grid" title="图标">${icon('grid', 14)}</button><button data-v="list" title="列表">${icon('list', 14)}</button></div>
        <button class="iconbtn" id="dv-multi" title="多选（也可以按住 Ctrl 或 Shift 点选）" aria-label="多选">${icon('check', 16)}</button>
        <button class="iconbtn" id="dv-ref" title="刷新">${icon('refresh', 16)}</button>
      </div>
    </div>
    <div id="dv-upbar"></div>
    <div id="dv-find"></div>
    <div class="drive-layout" id="dv-layout"><div class="card" id="dv-files" style="overflow:hidden"></div></div>
    <div id="dv-extra"></div>
  </div>`;
  const drawStorage = () => { const b = $('#dv-storage'); if (b) { b.innerHTML = storageCard(S.storage); const r = $('#st-refresh'); if (r) r.onclick = async (e) => { await busy(e.currentTarget, () => loadStorage(true)); drawStorage(); drawExtra(); loadDir(true); }; } };
  drawStorage();
  if (!S.storage || Date.now() - new Date(S.storage.updated) > 120000) loadStorage().then(() => { drawStorage(); drawExtra(); });
  const uploaded = () => { drawStorage(); drawExtra(); };
  const uploadFiles = (fileList) => addFiles(fileList, DV.path, uploaded);
  const uploadFolder = (picked) => confirmFolderUpload(picked, DV.path, uploaded);
  drawUpbar();
  const promptMkdir = (targetPath = DV.path, onDone = null) => {
    const d = sheet({
      title: '新建文件夹', sub: `位置：${esc((S.storage?.root || 'GBackup') + (targetPath ? '/' + targetPath : ''))}`,
      body: `<div class="field"><input class="inp" id="mk-n" placeholder="例如 常用工具" maxlength="80" autofocus style="height:44px;font-size:var(--fs-lg)"></div>`,
      foot: `<button class="btn gray" data-close>取消</button><button class="btn pri" id="mk-ok">创建</button>`,
    });
    const goMk = () => {
      const name = $('#mk-n', d.el).value.trim();
      if (!name) return $('#mk-n', d.el).focus();
      if (/[\\/]/.test(name) || name === '.' || name === '..') return toast('文件夹名称不合法', 'error');
      const newPath = targetPath ? targetPath + '/' + name : name;
      const curList = DV.cache[targetPath]?.entries || (DV.path === targetPath ? DV.entries : null);
      if (curList && curList.some(x => x.name === name)) return toast('已存在同名项目', 'error');
      const opt = { name, path: newPath, dir: true, size: -1, mtime: new Date().toISOString(), _syncing: true };
      if (DV.cache[targetPath]) DV.cache[targetPath].entries = [opt, ...DV.cache[targetPath].entries];
      if (DV.path === targetPath) {
        if (!DV.entries.some(x => x.path === newPath)) DV.entries = [opt, ...DV.entries];
        drawFiles(true);
      }
      d.close();
      if (onDone) onDone(name);
      setDriveSync(1);
      api('POST', '/api/drive/mkdir', { path: targetPath, name }).then(() => {
        opt._syncing = false;
        if (DV.path === targetPath) drawFiles(true);
      }).catch((err) => {
        if (DV.cache[targetPath]) DV.cache[targetPath].entries = DV.cache[targetPath].entries.filter(x => x.path !== newPath);
        if (DV.path === targetPath) { DV.entries = DV.entries.filter(x => x.path !== newPath); drawFiles(true); }
        toast('创建文件夹失败：' + err.message, 'error');
      }).finally(() => setDriveSync(-1));
    };
    $('#mk-ok', d.el).onclick = goMk;
    $('#mk-n', d.el).onkeydown = (e) => { if (e.key === 'Enter') { e.preventDefault(); goMk(); } };
  };
  DV.promptMkdir = promptMkdir;
  // A new input each time: clearing a used one can release a photo that is still being read.
  const pick = (folder, use) => {
    const inp = document.createElement('input');
    inp.type = 'file'; inp.hidden = true;
    if (folder) inp.webkitdirectory = true; else inp.multiple = true;
    inp.onchange = () => { inp.remove(); use(inp.files); };
    inp.oncancel = () => inp.remove();
    document.body.appendChild(inp); // some browsers ignore it otherwise
    inp.click();
  };
  const pickFiles = () => pick(false, uploadFiles), pickFolder = () => pick(true, (files) => uploadFolder(pickedFolder(files)));
  $('#dv-up').onclick = pickFiles;
  $('#dv-updir').onclick = pickFolder;
  const fbox = $('#dv-files');
  fbox.ondragover = (e) => { e.preventDefault(); fbox.classList.add('drop-over'); };
  fbox.ondragleave = (e) => { if (!fbox.contains(e.relatedTarget)) fbox.classList.remove('drop-over'); };
  fbox.ondrop = async (e) => {
    e.preventDefault(); fbox.classList.remove('drop-over');
    const entries = [...(e.dataTransfer.items || [])].map(i => i.webkitGetAsEntry?.()).filter(Boolean);
    if (!entries.some(x => x.isDirectory)) { if (e.dataTransfer.files?.length) uploadFiles(e.dataTransfer.files); return; }
    const dir = DV.path; // walking a big folder takes a while
    confirmFolderUpload(await walkEntries(entries), dir, uploaded);
  };
  fbox.onclick = (e) => {
    if (!e.target.closest('[data-p]') && !DV.multi) setMulti(false);
  };
  fbox.oncontextmenu = (ev) => {
    if (ev.target.closest('[data-p]')) return;
    ev.preventDefault();
    setMulti(false);
    ctxMenu(ev.clientX, ev.clientY, [
      { icon: 'folder', label: '新建文件夹', run: () => promptMkdir() },
      { icon: 'upload', label: '上传文件…', run: pickFiles },
      { icon: 'upload', label: '上传文件夹…', run: pickFolder },
      '-',
      { icon: 'refresh', label: '刷新', run: () => loadDir(true) },
    ]);
  };
  $('#dv-mk').onclick = () => promptMkdir();
  const onFind = (e) => { DV.q = e.target.value; runSearch(); };
  $('#dv-q').oninput = (e) => { if (!e.isComposing) onFind(e); }; // not for half-typed pinyin
  $('#dv-q').addEventListener('compositionend', onFind);
  $('#dv-q').onkeydown = (e) => { if (e.key === 'Escape' && !e.isComposing && DV.q) { e.preventDefault(); clearSearch(); } };
  const drawSort = () => $$('#dv-sort button').forEach(b => {
    const on = b.dataset.v === DV.sort, up = (DV.sort === 'name') !== DV.flip;
    b.classList.toggle('on', on);
    b.textContent = { name: '名称', date: '日期', size: '大小' }[b.dataset.v] + (on ? up ? ' ↑' : ' ↓' : '');
    b.title = on ? '再点一次反过来排' : '';
  });
  $$('#dv-sort button').forEach(b => b.onclick = () => {
    DV.flip = b.dataset.v === DV.sort && !DV.flip;
    DV.sort = b.dataset.v;
    try { localStorage.setItem('gb-sort', `${DV.sort}:${DV.flip ? 1 : 0}`); } catch (e) {}
    drawSort(); drawFiles(true);
  });
  drawSort();
  $('#dv-multi').onclick = () => setMulti(!DV.multi);
  $$('#dv-view button').forEach(b => { b.classList.toggle('on', b.dataset.v === DV.view); b.onclick = () => { DV.view = b.dataset.v; try { localStorage.setItem('gb-view', DV.view); } catch (e) {} $$('#dv-view button').forEach(x => x.classList.toggle('on', x === b)); drawFiles(true); }; });
  $('#dv-ref').onclick = () => searchingAll() ? runSearch(0, true) : loadDir(true);
  drawCrumbs(); drawExtra();
  await loadDir();
}
function drawCrumbs() {
  const parts = DV.path ? DV.path.split('/') : [];
  const lbl = (i, name) => {
    const e = DV.crumbLabels && DV.crumbLabels[parts.slice(0, i + 1).join('/')];
    return esc(e || name);
  };
  $('#dv-crumbs').innerHTML = `<button data-p="">${esc(S.storage?.root || 'GBackup')}</button>` + parts.map((p, i) => `<span class="sp">${icon('right', 13, '', 2.2)}</span><button data-p="${esc(parts.slice(0, i + 1).join('/'))}">${lbl(i, p)}</button>`).join('');
  $$('#dv-crumbs button').forEach(b => b.onclick = () => go('#/drive' + (b.dataset.p ? '/' + encodeURIComponent(b.dataset.p) : '')));
}
async function loadDir(force = false) {
  const box = $('#dv-files'); if (!box) return;
  const p = DV.path;
  const cached = DV.cache[p];
  if (cached && !force) {
    DV.entries = cached.entries;
    if (DV.pendingSel && cached.entries.some(e => e.path === DV.pendingSel)) DV.sel = DV.pendingSel;
    DV.pendingSel = null;
    DV.crumbLabels = Object.assign(DV.crumbLabels || {}, cached.crumbs || {});
    drawCrumbs();
    drawFiles(true);
  } else {
    DV.loading = true;
    box.innerHTML = `<div class="tiles">${Array.from({ length: 6 }, () => `<div class="tile no-anim"><div class="sk" style="width:56px;height:48px;border-radius:10px"></div><div class="sk" style="width:76%;margin-top:8px"></div></div>`).join('')}</div>`;
  }
  let quick = null, done = false; // what the panel remembers of this folder, until Google has answered
  if (!cached) {
    GET('/api/drive/list?quick=1&path=' + encodeURIComponent(p)).then(r => {
      if (done || r.unknown || DV.path !== p || DV.cache[p]) return;
      quick = r.entries;
      DV.cache[p] = { entries: r.entries, crumbs: r.crumbs || {}, ts: Date.now() };
      DV.entries = r.entries;
      if (DV.pendingSel && r.entries.some(e => e.path === DV.pendingSel)) DV.sel = DV.pendingSel;
      DV.crumbLabels = Object.assign(DV.crumbLabels || {}, r.crumbs || {});
      drawCrumbs();
      drawFiles();
    }).catch(() => {});
  }
  try {
    const r = await GET('/api/drive/list?path=' + encodeURIComponent(p)).finally(() => { done = true; });
    const prevSig = cached || quick ? entriesSig(DV.cache[p]?.entries || []) : '';
    const syncingItems = (DV.cache[p]?.entries || []).filter(x => x._syncing && !r.entries.some(y => y.path === x.path));
    const merged = syncingItems.length ? [...syncingItems, ...r.entries] : r.entries;
    DV.cache[p] = { entries: merged, crumbs: r.crumbs || {}, ts: Date.now() };
    if (DV.path !== p) return;
    DV.entries = merged;
    if (DV.pendingSel && merged.some(e => e.path === DV.pendingSel)) DV.sel = DV.pendingSel;
    DV.pendingSel = null;
    DV.crumbLabels = Object.assign(DV.crumbLabels || {}, r.crumbs || {});
    merged.forEach(e => { if (e.label) DV.crumbLabels[e.path] = e.label; });
    drawCrumbs();
    if (!(cached || quick) || force || prevSig !== entriesSig(merged)) drawFiles(!!(cached || quick));
  } catch (e) {
    if (quick) toast('读取文件夹失败，显示的是上次的内容：' + e.message, 'error');
    else if (!cached) box.innerHTML = `<div class="empty mini"><p>${esc(e.message)}</p>${/配置|服务账号/.test(e.message) ? '<a class="btn pri" style="margin-top:14px" href="#/settings">去设置</a>' : ''}</div>`;
  }
  DV.loading = false;
}
function sortedEntries() {
  const q = DV.q.trim().toLowerCase();
  const list = searchingAll() ? [...(DV.hits || [])] : DV.entries.filter(e => !q || (e.name + (e.label || '')).toLowerCase().includes(q));
  const cmp = { name: (a, b) => (a.label || a.name).localeCompare(b.label || b.name, 'zh'), date: (a, b) => new Date(b.mtime) - new Date(a.mtime), size: (a, b) => b.size - a.size }[DV.sort];
  const way = DV.flip ? -1 : 1;
  return list.sort((a, b) => (a.dir !== b.dir ? (a.dir ? -1 : 1) : way * cmp(a, b)));
}
function tileName(e) {
  const p = !e.dir && snapParts(e.name);
  return p ? `<span>${p.when}</span><span class="ext">${esc(p.ext)}</span>` : `<span>${esc(midEll(e.label || e.name, 22))}</span>`;
}
function entryIcon(e, s) {
  if (e.dir) return FOLDER(s);
  if (isImg(e.name)) {
    const cls = s >= 48 ? 'fi-img' : 'fi-s-img';
    return `<div class="${cls}"><img src="${esc(thumbUrl(e))}" alt="${esc(e.name)}" loading="lazy" decoding="async" onerror="this.style.display='none';this.nextElementSibling.style.display='grid'"><span class="fi-fb">${DOC(e.name, s * .72)}</span></div>`;
  }
  return DOC(e.name, s * .72);
}
const isTouchUI = () => window.matchMedia('(hover: none), (pointer: coarse)').matches || window.innerWidth <= 800;
function entryMeta(e) {
  if (e._syncing) return '同步中…';
  if (e.dir) return '';
  return snapParts(e.name) ? bytes(e.size) : `${bytes(e.size)} · ${fmt(e.mtime)}`;
}
function drawFiles(noAnim = false) {
  const box = $('#dv-files'); if (!box) return;
  const list = sortedEntries(), found = searchingAll();
  if (DV.picks.size) { const here = new Set(list.map(e => e.path)); DV.picks.forEach(p => { if (!here.has(p)) DV.picks.delete(p); }); }
  drawSelbar();
  if (found && !DV.hits) {
    box.innerHTML = DV.findErr ? `<div class="empty mini"><p>${esc(DV.findErr)}</p></div>` : `<div class="flist">${Array.from({ length: 4 }, () => '<div class="li"><div class="sk" style="width:30px;height:30px;border-radius:8px"></div><div class="sk grow" style="height:14px"></div></div>').join('')}</div>`;
    return;
  }
  if (!list.length) {
    box.innerHTML = `<div class="empty"><div class="art">${ficon(DV.q ? 'search' : 'cloud', 28)}</div><h4>${DV.q ? '没有找到' : DV.path ? '这个文件夹是空的' : '云盘里还没有备份'}</h4><p>${DV.q ? '换个关键词试试' : DV.path ? '右键可新建文件夹，或把文件、文件夹拖进来上传' : '运行一次备份任务，或右键新建文件夹 / 上传本地文件。'}</p></div>`;
    return;
  }
  const key = (e) => esc(e.path);
  if (DV.view === 'grid' && !found) { // results need room for their location
    box.innerHTML = `<div class="tiles">${list.map((e, i) => { const m = entryMeta(e); return `<div class="tile${noAnim ? ' no-anim' : ''}${e._syncing ? ' syncing' : ''}${DV.picks.has(e.path) ? ' picked' : ''}" data-p="${key(e)}"${noAnim ? '' : ` style="animation-delay:${Math.min(i, 16) * 14}ms"`}><div class="fi">${entryIcon(e, 52)}</div><div class="nm" title="${esc(e.label || e.name)}">${tileName(e)}</div>${m ? `<div class="meta">${m}</div>` : ''}</div>`; }).join('')}</div>`;
  } else {
    box.innerHTML = `<div class="flist"><div class="hd"><span style="width:34px"></span><span class="grow">名称</span><span class="col w hide-m">修改日期</span><span class="col">大小</span><span style="width:32px"></span></div>${list.map(e => `<div class="li${e._syncing ? ' syncing' : ''}${DV.picks.has(e.path) ? ' picked' : ''}" data-p="${key(e)}"><div class="fi-s">${entryIcon(e, 26)}</div><div class="grow">${(() => { if (found) return `<div class="t ell">${esc(e.label || e.name)}</div><div class="s ell" title="${esc(e.path)}">${esc(placeOf(e.path))}</div>`; const p = !e.dir && snapParts(e.name); return p ? `<div class="t ell">${p.when}</div><div class="s ell">${esc(e.name)}</div>` : `<div class="t ell">${esc(e.label || e.name)}</div>${e.label ? `<div class="s ell">${esc(e.name)}</div>` : ''}`; })()}</div><span class="col w hide-m">${e._syncing ? '同步中…' : fmt(e.mtime)}</span><span class="col">${e.dir ? (e.size >= 0 ? bytes(e.size) : '—') : bytes(e.size)}</span><button class="iconbtn sm row-more" type="button" title="更多操作">${icon('more', 15)}</button></div>`).join('')}</div>`;
  }
  if (DV.reveal && !found) {
    const n = $$('[data-p]', box).find(x => x.dataset.p === DV.reveal);
    if (n) { DV.reveal = null; n.scrollIntoView({ block: 'center' }); }
  }
  const byPath = new Map(list.map(e => [e.path, e]));
  $$('[data-p]', box).forEach(n => {
    const e = byPath.get(n.dataset.p);
    let lpTimer = null, lpFired = false, touching = false;
    const menu = (x, y) => {
      const many = DV.picks.has(e.path) && DV.picks.size > 1 ? picked() : null;
      if (!many && !DV.multi) pickEntry(e.path);
      ctxMenu(x, y, many ? manyActions(many) : entryActions(e), many ? null : e);
    };
    const more = $('.row-more', n);
    if (more) more.onclick = (ev) => { ev.stopPropagation(); const r = more.getBoundingClientRect(); menu(r.right, r.bottom + 4); };
    n.ontouchstart = (ev) => {
      lpFired = false;
      if (ev.target.closest('.row-more')) return;
      touching = true;
      lpTimer = setTimeout(() => {
        lpFired = true;
        navigator.vibrate?.(12);
        if (!DV.multi) { DV.multi = true; DV.picks = new Set(); }
        pickEntry(e.path, { toggle: true });
      }, 450);
    };
    n.ontouchmove = () => { clearTimeout(lpTimer); };
    n.ontouchend = n.ontouchcancel = () => { clearTimeout(lpTimer); setTimeout(() => { touching = false; }, 50); };
    n.onclick = (ev) => {
      if (lpFired) { lpFired = false; ev.preventDefault(); return; }
      if (ev.shiftKey && DV.picks.size) return pickEntry(e.path, { range: true });
      if (DV.multi || ev.ctrlKey || ev.metaKey) return pickEntry(e.path, { toggle: true });
      if (!isTouchUI()) return pickEntry(e.path);
      if (e.dir || viewKind(e.name)) return openEntry(e);
      ev.stopPropagation(); // a tap must not start a big download by itself
      menu(ev.clientX, ev.clientY);
    };
    n.ondblclick = (ev) => { if (!isTouchUI() && !DV.multi && !ev.ctrlKey && !ev.metaKey && !ev.shiftKey) openEntry(e); };
    n.oncontextmenu = (ev) => { ev.preventDefault(); ev.stopPropagation(); if (!touching) menu(ev.clientX, ev.clientY); };
  });
}
function openEntry(e) {
  if (e.dir) goFolder(e.path);
  else if (viewKind(e.name)) openViewer(e);
  else download(driveDl(e.path), e.name, e.size);
}
function entryActions(e) {
  const a = [];
  if (e.dir) {
    a.push({ icon: 'folder', label: '打开', run: () => openEntry(e) });
    a.push({ icon: 'download', label: '打包下载（ZIP）', run: () => downloadEntries([e]) });
  }
  else {
    if (viewKind(e.name)) a.push({ icon: isImg(e.name) ? 'image' : 'file', label: isImg(e.name) ? '预览图片' : '在线预览', run: () => openViewer(e) });
    a.push({ icon: 'download', label: '下载', run: () => download(driveDl(e.path), e.name, e.size) });
    a.push({ icon: 'share', label: '分享链接…', run: () => GB.shareFile(e.path, e.name, e.size) });
  }
  if (searchingAll()) a.push({ icon: 'folder', label: '打开所在文件夹', run: () => goFolder(parentOf(e.path), e.path) });
  if (!e.dir && e.kind === 'archive' && e.job_id) a.push({ icon: 'restore', label: '还原到服务器…', run: () => GB.restore(e.job_id, e.name) });
  if (e.dir && e.job_id) a.push({ icon: 'stack', label: '查看任务', run: () => go('#/jobs/' + e.job_id) });
  if (e.dir && e.agent_id) a.push({ icon: 'server', label: '查看服务器', run: () => go('#/agents/' + e.agent_id) });
  a.push('-');
  if (canRename(e)) a.push({ icon: 'pencil', label: '重命名…', run: () => renameEntry(e) });
  a.push({ icon: 'move', label: '移动到…', run: () => openFolderPicker([e], 'move') });
  a.push({ icon: 'copy', label: '复制到…', run: () => openFolderPicker([e], 'copy') });
  a.push({ icon: 'info', label: '查看属性', run: () => showProperties(e) });
  a.push({ icon: 'link', label: '复制路径', run: () => copyText((S.storage?.root || 'GBackup') + '/' + e.path) });
  a.push('-');
  a.push({ icon: 'trash', label: '移入回收站…', danger: true, run: () => deleteEntries([e]) });
  return a;
}
// ---------- names that are taken ----------
const splitName = (name, dir) => {
  const m = dir ? null : name.match(/^(.+?)((?:\.tar\.(?:zst|gz)(?:\.enc)?)|\.[^.]+)$/i);
  return m ? [m[1], m[2]] : [name, ''];
};
function freeName(taken, name) {
  const [base, ext] = splitName(name);
  for (let i = 2; taken.has(name); i++) name = `${base} (${i})${ext}`;
  return name;
}
// Resolves to 'keep', 'replace', 'skip' or '' (stop here). all: offer the same answer for the rest.
function askTaken({ names, merge = false, all = false, upload = false }) {
  return new Promise((resolve) => {
    let answer = '', same = false;
    const n = names.length, what = merge ? '文件夹' : '文件';
    const rows = [
      ['keep', 'copy', '两个都保留', n > 1 ? '新的自动改名，例如加上 (2)' : `新的改名为「${esc(merge ? names[0] + ' (2)' : freeName(new Set(names), names[0]))}」这样的名字`],
      ['replace', 'refresh', merge ? '合并文件夹' : '替换', merge ? '里面同名的旧文件放进回收站，其余保留' : '旧文件放进回收站，保留期内可以恢复'],
      ['skip', 'x', '跳过', upload ? '不上传同名的文件，其余照常上传' : '这一项不动'],
    ];
    const d = sheet({
      title: n > 1 ? `有 ${n} 个同名文件` : `已经有同名${what}`,
      sub: `<span class="ell" style="display:block">${names.slice(0, 3).map(esc).join('、')}${n > 3 ? ` 等 ${n} 个` : ''}</span>`,
      body: `<div class="choices">${rows.map(([v, i, t, s]) => `<button type="button" data-v="${v}">${icon(i, 18)}<span><b>${t}</b><small>${s}</small></span></button>`).join('')}</div>
        ${all ? '<label class="ask-all"><input type="checkbox" id="tk-all">后面遇到同名的也这样处理</label>' : ''}`,
      foot: '<button class="btn gray" data-close>取消</button>',
      onClose: () => resolve([answer, same]),
    });
    $$('.choices button', d.el).forEach(b => b.onclick = () => { answer = b.dataset.v; same = !!$('#tk-all', d.el)?.checked; d.close(); });
  });
}
// One change on the drive. If the name is taken it asks what to do, and resolves to null if nothing
// was done. memo carries an answer over to the rest of a selection.
async function fileOp(url, body, name, memo = {}) {
  let policy = '';
  for (;;) {
    try { return await api('POST', url, policy ? { ...body, on_conflict: policy } : body); }
    catch (e) {
      if (!e.data?.conflict || policy) throw e;
      const kind = e.data.merge ? 'merge' : 'file';
      if (!memo[kind]) {
        const [answer, same] = await askTaken({ names: [name], merge: !!e.data.merge, all: !!memo.more });
        if (!answer) { memo.stop = true; return null; }
        if (same) memo[kind] = answer;
        policy = answer;
      } else policy = memo[kind];
      if (policy === 'skip') return null;
    }
  }
}

// ---------- changing files ----------
const itemsText = (list) => list.length === 1 ? `「${list[0].label || list[0].name}」` : ` ${list.length} 项`;
// A backup's checksum follows it by itself.
const withoutCompanions = (list) => { const all = new Set(list.map(e => e.path)); return list.filter(e => !(e.path.endsWith('.sha256') && all.has(e.path.slice(0, -7)))); };
function forgetHere(e) {
  const dir = parentOf(e.path), gone = (x) => x.path === e.path || x.path === e.path + '.sha256';
  dropHit(e.path);
  if (DV.cache[dir]) DV.cache[dir].entries = DV.cache[dir].entries.filter(x => !gone(x));
  if (DV.path === dir) DV.entries = DV.entries.filter(x => !gone(x));
  if (e.dir) Object.keys(DV.cache).forEach(k => { if (k === e.path || k.startsWith(e.path + '/')) delete DV.cache[k]; });
  DV.picks.delete(e.path);
}
// The list is right at once; this checks it and updates the numbers around it.
function afterChange() {
  if ($('#dv-files')) { if (searchingAll()) runSearch(0, true); else loadDir(); }
  loadStorage(true).then(() => { const b = $('#dv-storage'); if (b) b.innerHTML = storageCard(S.storage); });
  GET('/api/overview').then(updateTop).catch(() => {});
}
function failedNote(failed, verb) {
  if (failed.length === 1) return toast(`${failed[0][0]}：${verb}失败：${failed[0][1]}`, 'error');
  sheet({ title: `${failed.length} 项${verb}失败`, body: failed.slice(0, 100).map(([n, m]) => `<div style="padding:7px 0"><div class="small" style="font-weight:600;word-break:break-all">${esc(n)}</div><div class="xs muted" style="word-break:break-word">${esc(m)}</div></div>`).join(''), foot: '<button class="btn gray" data-close>关闭</button>' });
}
async function transferEntries(list, mode, dest) {
  const isMove = mode === 'move', verb = isMove ? '移动' : '复制';
  list = withoutCompanions(list);
  const memo = { more: list.length > 1 }, failed = [];
  let ok = 0;
  if (isMove) { list.forEach(e => { e._syncing = true; }); drawFiles(true); }
  setDriveSync(1);
  for (const e of list) {
    if (memo.stop) break;
    try {
      const r = await fileOp(`/api/drive/${mode}`, { from: e.path, to_dir: dest, dir: !!e.dir }, e.label || e.name, memo);
      if (!r) continue;
      ok++;
      if (isMove) { forgetHere(e); drawFiles(true); }
    } catch (err) { failed.push([e.label || e.name, err.message]); }
  }
  list.forEach(e => { delete e._syncing; });
  setDriveSync(-1);
  Object.keys(DV.cache).forEach(k => { if (k === dest || k.startsWith(dest + '/')) delete DV.cache[k]; });
  DV.multi = false; DV.sel = null;
  drawFiles(true);
  if (failed.length) failedNote(failed, verb);
  else if (ok) toast(`已${verb}${ok > 1 ? ` ${ok} 项` : ''}`);
  if (ok || failed.length) afterChange();
}
async function deleteEntries(list) {
  list = withoutCompanions(list);
  if (!list.length) return;
  const one = list.length === 1 ? list[0] : null, size = list.reduce((n, e) => n + Math.max(0, e.size), 0);
  if (!await confirmDlg({
    title: '移入回收站？', ok: '移入回收站', danger: true,
    body: `${one ? `<b style="word-break:break-all">${esc(one.label || one.name)}</b>` : `选中的 <b>${list.length}</b> 项`}${size ? ` · ${bytes(size)}` : ''}<br>保留期满前可以在回收站随时恢复。`,
  })) return;
  list.forEach(forgetHere);
  DV.multi = false; DV.sel = null;
  drawFiles(true);
  setDriveSync(1);
  const failed = [], queue = [...list];
  let days = 14;
  const worker = async () => {
    for (let e; (e = queue.shift());) {
      try { days = (await api('POST', '/api/drive/delete', { path: e.path, dir: !!e.dir, size: Math.max(0, e.size) })).trash_days || days; }
      catch (err) { failed.push([e.label || e.name, err.message]); }
    }
  };
  await Promise.all([worker(), worker(), worker()]);
  setDriveSync(-1);
  if (failed.length) { DV.cache = {}; failedNote(failed, '移入回收站'); }
  else toast(`${one ? '已' : `${list.length} 项已`}移入回收站（保留 ${days} 天）`);
  afterChange();
}
const canRename = (e) => !(e.dir && (e.job_id || e.agent_id));
function renameEntry(e) {
  const [base] = splitName(e.name, e.dir);
  const d = sheet({
    title: '重命名',
    body: `<input class="inp" id="rn-n" value="${esc(e.name)}" maxlength="200" autocomplete="off" spellcheck="false" style="height:44px;font-size:var(--fs-lg)">${e.kind === 'archive' && e.job_id ? '<div class="help" style="margin-top:10px">这是备份快照。改掉名字里的任务名或时间后，它可能不再参与自动清理。</div>' : ''}`,
    foot: '<button class="btn gray" data-close>取消</button><button class="btn pri" id="rn-ok">重命名</button>',
  });
  const inp = $('#rn-n', d.el);
  setTimeout(() => { inp.focus(); inp.setSelectionRange(0, base.length); }, 60);
  const save = async () => {
    const name = inp.value.trim();
    if (!name || /[\\/]/.test(name) || name === '.' || name === '..') return toast('名称不能为空，也不能包含 / 和 \\', 'error');
    d.close();
    if (name === e.name) return;
    setDriveSync(1);
    try {
      const r = await fileOp('/api/drive/rename', { path: e.path, name, dir: !!e.dir }, name);
      if (!r) return;
      const dir = parentOf(e.path), old = DV.path === dir ? DV.entries : DV.cache[dir]?.entries || [];
      forgetHere(e);
      const now = { ...e, path: r.path, name: r.path.split('/').pop() };
      const list = [now, ...old.filter(x => x.path !== e.path && x.path !== e.path + '.sha256' && x.path !== now.path)];
      if (DV.cache[dir]) DV.cache[dir].entries = list;
      if (DV.path === dir) DV.entries = list;
      DV.sel = now.path;
      drawFiles(true);
      toast('已重命名');
      afterChange();
    } catch (err) { toast('重命名失败：' + err.message, 'error'); }
    finally { setDriveSync(-1); }
  };
  $('#rn-ok', d.el).onclick = save;
  inp.onkeydown = (ev) => { if (ev.key === 'Enter' && !ev.isComposing) { ev.preventDefault(); save(); } };
}
async function downloadEntries(list) {
  if (list.length === 1 && !list[0].dir) return download(driveDl(list[0].path), list[0].name, list[0].size);
  toast('正在准备打包…', 'info');
  try {
    const r = await api('POST', '/api/drive/zip', { items: list.map(e => ({ path: e.path, dir: !!e.dir })) });
    if (!r.files) return toast('文件夹里没有文件', 'error');
    const a = document.createElement('a');
    a.href = '/api/drive/zip/' + r.id; a.download = r.name;
    document.body.appendChild(a); a.click(); a.remove();
    toast(`开始下载 ${r.files} 个文件，共 ${bytes(r.size)}`);
  } catch (e) { toast('打包失败：' + e.message, 'error'); }
}

// ---------- selection ----------
const picked = () => sortedEntries().filter(e => DV.picks.has(e.path));
function showPicks() {
  $$('#dv-files [data-p]').forEach(n => n.classList.toggle('picked', DV.picks.has(n.dataset.p)));
  drawSelbar();
}
function setMulti(on) {
  DV.multi = on;
  if (!on) DV.sel = null;
  showPicks();
}
function pickEntry(path, { toggle = false, range = false } = {}) {
  if (range && DV.anchor) {
    const all = sortedEntries().map(e => e.path), a = all.indexOf(DV.anchor), b = all.indexOf(path);
    if (a >= 0 && b >= 0) { DV.picks = new Set(all.slice(Math.min(a, b), Math.max(a, b) + 1)); return showPicks(); }
  }
  if (toggle) { if (!DV.picks.delete(path)) DV.picks.add(path); }
  else DV.picks = new Set([path]);
  DV.anchor = path;
  showPicks();
}
function drawSelbar() {
  let bar = $('#selbar');
  $('#dv-multi')?.classList.toggle('on', DV.multi);
  if (!$('#dv-files') || !(DV.multi || DV.picks.size > 1)) { bar?.remove(); document.body.classList.remove('selecting'); return; }
  if (!bar) {
    bar = document.createElement('div');
    bar.id = 'selbar'; bar.className = 'selbar';
    document.body.appendChild(bar);
    document.body.classList.add('selecting');
  }
  const list = picked(), n = list.length, size = list.reduce((s, e) => s + Math.max(0, e.size), 0), off = n ? '' : ' disabled';
  bar.innerHTML = `<div class="sb-n"><b>已选 ${n} 项</b>${size ? `<span>${bytes(size)}</span>` : ''}</div>
    <div class="sb-a"><button data-a="all">${icon('check', 18)}<span>全选</span></button><button data-a="down"${off}>${icon('download', 18)}<span>下载</span></button><button data-a="move"${off}>${icon('move', 18)}<span>移动</span></button><button data-a="copy"${off}>${icon('copy', 18)}<span>复制</span></button><button data-a="del" class="red"${off}>${icon('trash', 18)}<span>删除</span></button>${n === 1 ? `<button data-a="more">${icon('more', 18)}<span>更多</span></button>` : ''}</div>
    <button class="iconbtn sm" data-a="x" title="退出多选" aria-label="退出多选">${icon('x', 14, '', 2.2)}</button>`;
  $$('[data-a]', bar).forEach(b => b.onclick = (ev) => {
    ev.stopPropagation(); // the click that closes menus
    const r = b.getBoundingClientRect();
    ({
      all: () => { const all = sortedEntries(); DV.picks = new Set(DV.picks.size === all.length ? [] : all.map(e => e.path)); showPicks(); },
      down: () => downloadEntries(list),
      move: () => openFolderPicker(list, 'move'),
      copy: () => openFolderPicker(list, 'copy'),
      del: () => deleteEntries(list),
      more: () => ctxMenu(r.left, r.top - 320, entryActions(list[0]), list[0]),
      x: () => setMulti(false),
    })[b.dataset.a]();
  });
}
const manyActions = (list) => [
  { icon: 'download', label: `打包下载 ${list.length} 项`, run: () => downloadEntries(list) },
  '-',
  { icon: 'move', label: '移动到…', run: () => openFolderPicker(list, 'move') },
  { icon: 'copy', label: '复制到…', run: () => openFolderPicker(list, 'copy') },
  '-',
  { icon: 'trash', label: '移入回收站…', danger: true, run: () => deleteEntries(list) },
];
document.addEventListener('keydown', (ev) => {
  if (ev.defaultPrevented) return;
  if (VIEW) {
    if (ev.target.matches?.('video, audio, input')) return;
    if (ev.key === 'ArrowLeft') { ev.preventDefault(); VIEW.step(-1); }
    if (ev.key === 'ArrowRight') { ev.preventDefault(); VIEW.step(1); }
    return;
  }
  if (!$('#dv-files') || layers.length || $('#ctx') || ev.isComposing || ev.target.closest?.('input, textarea, select, [contenteditable], .chatwin')) return;
  const all = sortedEntries(), list = picked(), mod = ev.ctrlKey || ev.metaKey;
  const act = (fn) => { ev.preventDefault(); fn(); };
  if (mod && ev.key.toLowerCase() === 'a') return act(() => { DV.picks = new Set(all.map(e => e.path)); showPicks(); });
  if (mod || ev.altKey) return;
  if (ev.key === 'Escape' && (DV.multi || DV.picks.size)) return act(() => setMulti(false));
  if (ev.key === 'Backspace' && DV.path && !searchingAll()) return act(() => goFolder(parentOf(DV.path), DV.path));
  if (ev.key === 'Delete' && list.length) return act(() => deleteEntries(list));
  // Enter on a focused button presses that button
  if (ev.key === 'Enter' && list.length === 1 && !ev.target.closest?.('button, a')) return act(() => openEntry(list[0]));
  if (ev.key === 'F2' && list.length === 1 && canRename(list[0])) return act(() => renameEntry(list[0]));
  if (!/^Arrow/.test(ev.key) || !all.length) return;
  const tiles = $$('#dv-files .tile'), cols = tiles.length ? Math.max(1, tiles.filter(t => t.offsetTop === tiles[0].offsetTop).length) : 1;
  const by = { ArrowUp: -cols, ArrowDown: cols, ArrowLeft: tiles.length ? -1 : 0, ArrowRight: tiles.length ? 1 : 0 }[ev.key];
  if (!by) return;
  act(() => {
    const at = all.findIndex(e => e.path === (DV.picks.has(DV.cursor) ? DV.cursor : DV.anchor));
    const to = all[at < 0 || !DV.picks.size ? 0 : Math.min(all.length - 1, Math.max(0, at + by))];
    pickEntry(to.path, { range: ev.shiftKey });
    DV.cursor = to.path;
    $$('#dv-files [data-p]').find(n => n.dataset.p === to.path)?.scrollIntoView({ block: 'nearest' });
  });
});
window.addEventListener('hashchange', () => { closeViewer(); if (!$('#dv-files')) drawSelbar(); });

// ---------- viewer ----------
const VIEW_EXT = {
  pdf: /\.pdf$/i, video: /\.(mp4|m4v|mov|webm|ogv)$/i, audio: /\.(mp3|m4a|aac|wav|ogg|oga|opus|flac)$/i,
  text: /\.(txt|log|md|csv|tsv|json|ya?ml|xml|ini|conf|cfg|toml|env|properties|sh|bat|ps1|py|js|ts|go|php|java|c|h|cpp|rs|rb|sql|css|html?|vue|srt|vtt|sha256|service)$/i,
};
const viewKind = (name) => isImg(name) ? 'image' : Object.keys(VIEW_EXT).find(k => VIEW_EXT[k].test(name)) || '';
const TEXT_MAX = 512 * 1024;
let VIEW = null;
function closeViewer() {
  if (!VIEW) return;
  VIEW.ctl.abort();
  $$('video, audio', VIEW.el).forEach(m => { m.pause(); m.removeAttribute('src'); m.load(); }); // or it goes on loading
  VIEW.el.remove();
  VIEW = null;
}
function openViewer(entry) {
  closeViewer();
  const kind = viewKind(entry.name);
  let list = $('#dv-files') ? sortedEntries().filter(x => !x.dir && viewKind(x.name) === kind) : [];
  let at = list.findIndex(x => x.path === entry.path);
  if (at < 0) { list = [entry]; at = 0; }
  const el = document.createElement('div');
  el.className = 'lb-veil'; el.id = 'lb';
  el.innerHTML = `<div class="lb-top">
      <div class="grow" style="min-width:0"><div class="nm"></div><div class="sz"></div></div>
      <button class="btn sm" id="lb-sh">${icon('share', 14)}<span>分享</span></button>
      <button class="btn sm" id="lb-dl">${icon('download', 14)}<span>下载</span></button>
      <button class="iconbtn" id="lb-x" title="关闭" aria-label="关闭">${icon('x', 18, '', 2.2)}</button>
    </div>
    <div class="lb-stage" id="lb-st"></div>
    ${list.length > 1 ? `<button class="lb-nav prev" aria-label="上一个">${icon('left', 22, '', 2.2)}</button><button class="lb-nav next" aria-label="下一个">${icon('right', 22, '', 2.2)}</button>` : ''}`;
  document.body.appendChild(el);
  const stage = $('#lb-st', el), view = VIEW = { el, ctl: new AbortController(), step };
  const problem = (msg, e) => {
    stage.innerHTML = `<div class="lb-msg"><p>${esc(msg)}</p><button class="btn">${icon('download', 14)}下载</button></div>`;
    $('.btn', stage).onclick = () => download(driveDl(e.path), e.name, e.size);
  };
  function step(by) {
    const to = at + by;
    if (to < 0 || to >= list.length) return;
    at = to; show();
  }
  function show() {
    view.ctl.abort();
    const ctl = view.ctl = new AbortController(), e = list[at], url = previewUrl(e);
    const live = () => VIEW === view && !ctl.signal.aborted;
    $$('video, audio', stage).forEach(m => { m.pause(); m.removeAttribute('src'); m.load(); });
    $('.nm', el).textContent = e.name;
    $('.sz', el).textContent = [e.size >= 0 ? bytes(e.size) : '', list.length > 1 ? `${at + 1} / ${list.length}` : ''].filter(Boolean).join(' · ');
    $('.prev', el)?.toggleAttribute('disabled', at === 0);
    $('.next', el)?.toggleAttribute('disabled', at === list.length - 1);
    if (DV.entries.includes(e) || DV.hits?.includes(e)) { DV.anchor = e.path; if (!DV.multi) { DV.sel = e.path; showPicks(); } }
    if (kind === 'image') {
      // the small picture is there at once and makes room for the original
      stage.innerHTML = '<img class="lb-small" alt=""><span class="spin lb-spin"></span>';
      const small = $('img', stage);
      small.onerror = () => { small.style.visibility = 'hidden'; };
      small.src = thumbUrl(e);
      const big = new Image();
      big.alt = e.name;
      big.onload = () => {
        if (!live()) return;
        stage.replaceChildren(big);
        const next = list[at + 1]; // most people go on
        if (next && next.size < 20 * 1024 * 1024) new Image().src = previewUrl(next);
      };
      big.onerror = () => { if (live()) problem('这张图片打不开，可能已损坏，或浏览器不支持这种格式', e); };
      big.src = url;
      ctl.signal.addEventListener('abort', () => { if (!big.complete) big.src = ''; });
    } else if (kind === 'video' || kind === 'audio') {
      stage.innerHTML = `<${kind} controls playsinline preload="metadata"></${kind}>`;
      const m = stage.firstChild;
      m.onerror = () => { if (live()) problem('浏览器放不了这个文件，可能是编码不支持。可以下载后播放', e); };
      m.src = url;
    } else if (kind === 'pdf') {
      if (navigator.pdfViewerEnabled === false || matchMedia('(pointer: coarse)').matches) {
        stage.innerHTML = `<div class="lb-msg"><p>手机浏览器不能在这里直接显示 PDF</p><a class="btn" href="${esc(url)}" target="_blank" rel="noopener">${icon('link', 14)}在新页面打开</a></div>`;
      } else stage.innerHTML = `<iframe title="${esc(e.name)}" src="${esc(url)}"></iframe>`;
    } else {
      stage.innerHTML = '<span class="spin lb-spin"></span>';
      readText(e, url, ctl.signal).then(([text, cut]) => {
        if (!live()) return;
        stage.innerHTML = `<div class="lb-text">${cut ? `<div class="note">文件较大，只显示前 ${bytes(TEXT_MAX)}。完整内容请下载查看。</div>` : ''}<pre></pre></div>`;
        $('pre', stage).textContent = text || '（空文件）';
      }).catch(err => { if (live()) problem('打开失败：' + err.message, e); });
    }
  }
  $('#lb-x', el).onclick = closeViewer;
  $('#lb-sh', el).onclick = () => { const e = list[at]; closeViewer(); GB.shareFile(e.path, e.name, e.size); };
  $('#lb-dl', el).onclick = () => { const e = list[at]; download(driveDl(e.path), e.name, e.size); };
  $('.prev', el)?.addEventListener('click', () => step(-1));
  $('.next', el)?.addEventListener('click', () => step(1));
  let start = null, swiped = 0;
  stage.onclick = (ev) => { if (ev.target === stage && Date.now() - swiped > 400) closeViewer(); };
  // sideways swipes change the picture, unless it is zoomed in
  stage.addEventListener('touchstart', (ev) => { start = ev.touches.length === 1 && kind === 'image' && (window.visualViewport?.scale || 1) < 1.05 ? [ev.touches[0].clientX, ev.touches[0].clientY] : null; }, { passive: true });
  stage.addEventListener('touchmove', (ev) => { if (ev.touches.length > 1) start = null; }, { passive: true });
  stage.addEventListener('touchend', (ev) => {
    if (!start) return;
    const dx = ev.changedTouches[0].clientX - start[0], dy = ev.changedTouches[0].clientY - start[1];
    start = null;
    if (Math.abs(dx) < 50 || Math.abs(dx) < Math.abs(dy) * 1.5) return;
    swiped = Date.now();
    step(dx < 0 ? 1 : -1);
  });
  show();
}
async function readText(e, url, signal) {
  if (e.size === 0) return ['', false];
  const r = await fetch(url, { headers: { Range: `bytes=0-${TEXT_MAX - 1}` }, credentials: 'same-origin', cache: 'no-store', signal });
  if (r.status === 401) { closeViewer(); showLogin(); throw new Error('请先登录'); }
  if (!r.ok) { const d = await r.json().catch(() => null); throw new Error((d && d.error) || `请求失败（${r.status}）`); }
  const b = new Uint8Array(await r.arrayBuffer()), cut = e.size > b.length;
  const type = b[0] === 0xff && b[1] === 0xfe ? 'utf-16le' : b[0] === 0xfe && b[1] === 0xff ? 'utf-16be' : 'utf-8';
  // stream: a character that is cut off at the end is no error
  try { return [new TextDecoder(type, { fatal: true }).decode(b, { stream: cut }), cut]; }
  catch (err) { return [new TextDecoder('gb18030').decode(b), cut]; } // older Chinese Windows files
}

function showProperties(e) {
  const img = !e.dir && isImg(e.name);
  const kind = e.dir ? (e.job_id ? '任务文件夹' : e.agent_id ? '服务器文件夹' : '文件夹') : img ? '图片文件' : e.kind === 'archive' ? (e.encrypted ? '加密备份快照' : '备份快照') : e.kind === 'checksum' ? 'SHA-256 校验文件' : '文件';
  const loc = [S.storage?.root || 'GBackup', ...e.path.split('/').slice(0, -1).map((seg, i, arr) => (DV.crumbLabels || {})[arr.slice(0, i + 1).join('/')] || seg)].join(' / ');
  const kv = (k, v) => `<div class="kv"><span class="k muted">${k}</span><span class="v" style="color:var(--label)">${v}</span></div>`;
  const d = sheet({
    title: '属性',
    body: `<div class="prop-head">
        ${img ? `<img class="insp-thumb" id="pr-img" src="${esc(thumbUrl(e))}" onerror="this.onerror=null;this.src=this.src.replace('/thumb?','/preview?')" alt="${esc(e.name)}">` : `<div class="big">${entryIcon(e, 84)}</div>`}
        <h3>${esc(e.label || e.name)}</h3>
        <div class="kind">${kind}</div>
      </div>
      <div class="prop-props">
        ${kv('大小', e.size >= 0 ? bytes(e.size) : '—')}
        ${e.dir ? '' : kv('修改时间', fmt(e.mtime, true))}
        ${e.label ? kv('文件夹名', esc(e.name)) : ''}
        ${kv('位置', `<span title="${esc(e.path)}">${esc(loc)}</span>`)}
        ${e.encrypted ? kv('加密', 'AES-256') : ''}
      </div>
      <div class="prop-acts">
        ${e.dir ? `<button class="btn pri" data-a="open">${icon('folder', 15)}打开</button><button class="btn" data-a="zip">${icon('download', 15, '', 2.2)}打包下载</button>` : `${viewKind(e.name) ? `<button class="btn pri" data-a="preview">${icon(img ? 'image' : 'file', 15)}${img ? '查看大图' : '在线预览'}</button>` : ''}<a class="btn ${viewKind(e.name) ? '' : 'pri'}" ${dlAttrs(driveDl(e.path), e.name, e.size)}>${icon('download', 15, '', 2.2)}下载</a><button class="btn" data-a="share">${icon('share', 15)}分享</button>`}
        ${canRename(e) ? `<button class="btn" data-a="rename">${icon('pencil', 15)}重命名</button>` : ''}
        <button class="btn" data-a="move">${icon('move', 15)}移动</button>
        <button class="btn" data-a="copy">${icon('copy', 15)}复制</button>
        ${!e.dir && e.kind === 'archive' && e.job_id ? `<button class="btn" data-a="restore">${icon('restore', 15)}还原</button>` : ''}
        ${e.dir && e.job_id ? `<button class="btn" data-a="job">${icon('stack', 15)}查看任务</button>` : ''}
        <button class="btn red" data-a="del" style="margin-left:auto">${icon('trash', 15)}删除</button>
      </div>`,
    foot: `<button class="btn gray" data-close>关闭</button>`,
  });
  const im = $('#pr-img', d.el);
  if (im) im.onclick = () => { d.close(); openViewer(e); };
  $$('[data-a]', d.el).forEach(b => b.onclick = () => {
    const a = b.dataset.a;
    d.close();
    ({
      open: () => openEntry(e),
      preview: () => openViewer(e),
      zip: () => downloadEntries([e]),
      rename: () => renameEntry(e),
      share: () => GB.shareFile(e.path, e.name, e.size),
      move: () => openFolderPicker([e], 'move'),
      copy: () => openFolderPicker([e], 'copy'),
      restore: () => GB.restore(e.job_id, e.name),
      job: () => go('#/jobs/' + e.job_id),
      del: () => deleteEntries([e]),
    })[a]?.();
  });
}
function openFolderPicker(items, mode) {
  const isMove = mode === 'move', one = items.length === 1 ? items[0] : null;
  const srcParent = parentOf(items[0].path);
  const inside = (p) => items.some(e => e.dir && (p === e.path || p.startsWith(e.path + '/')));
  let cur = srcParent;
  const rootName = S.storage?.root || 'GBackup';
  const labels = Object.assign({}, DV.crumbLabels || {});
  const d = sheet({
    title: isMove ? '移动到文件夹' : '复制到文件夹',
    sub: one ? `${one.dir ? '文件夹' : '文件'}：${esc(one.label || one.name)}` : `选中的 ${items.length} 项`,
    body: `<div class="fp-bar">
        <div class="crumbs" id="fp-crumbs"></div>
        <button class="btn sm" id="fp-mk">${icon('folder', 14)}新建</button>
      </div>
      <div class="fp-list" id="fp-list"><div class="fp-empty">加载中…</div></div>`,
    foot: `<span class="xs muted ell" id="fp-dest" style="margin-right:auto;max-width:50%"></span><button class="btn gray" data-close>取消</button><button class="btn pri" id="fp-ok">${isMove ? '移动到此处' : '复制到此处'}</button>`,
  });
  const drawBar = () => {
    const parts = cur ? cur.split('/') : [];
    const lbl = (i, seg) => esc(labels[parts.slice(0, i + 1).join('/')] || seg);
    $('#fp-crumbs', d.el).innerHTML = `<button data-p="">${esc(rootName)}</button>` + parts.map((p, i) => `<span class="sp">${icon('right', 13, '', 2.2)}</span><button data-p="${esc(parts.slice(0, i + 1).join('/'))}">${lbl(i, p)}</button>`).join('');
    $$('#fp-crumbs button', d.el).forEach(b => b.onclick = () => load(b.dataset.p));
    const destLabel = [rootName, ...parts.map((p, i) => labels[parts.slice(0, i + 1).join('/')] || p)].join(' / ');
    $('#fp-dest', d.el).textContent = '目标：' + destLabel;
    const sameMove = isMove && items.every(e => parentOf(e.path) === cur);
    const selfSub = inside(cur);
    const okBtn = $('#fp-ok', d.el);
    okBtn.disabled = sameMove || selfSub;
  };
  const renderList = (entries) => {
    const list = $('#fp-list', d.el); if (!list) return;
    const dirs = (entries || []).filter(x => x.dir);
    const rows = [];
    if (cur) {
      const up = cur.includes('/') ? cur.split('/').slice(0, -1).join('/') : '';
      rows.push(`<div class="fp-row" data-go="${esc(up)}">${icon('left', 15, 'muted', 2.2)}<span class="grow muted">返回上一级</span></div>`);
    }
    dirs.forEach(f => {
      const dis = inside(f.path);
      rows.push(`<div class="fp-row${dis ? ' dis' : ''}" data-go="${esc(f.path)}">${FOLDER(24)}<span class="grow ell">${esc(f.label || f.name)}</span>${icon('right', 14, 'muted', 2)}</div>`);
    });
    if (!dirs.length && !cur) list.innerHTML = `<div class="fp-empty">暂无子文件夹，可直接放在根目录或点击右上角新建</div>`;
    else if (!dirs.length) list.innerHTML = rows.join('') + `<div class="fp-empty" style="min-height:110px">此文件夹下没有子文件夹</div>`;
    else list.innerHTML = rows.join('');
    $$('[data-go]', list).forEach(row => row.onclick = () => load(row.dataset.go));
  };
  const load = async (p) => {
    cur = p;
    drawBar();
    const list = $('#fp-list', d.el);
    const cached = DV.cache[p];
    if (cached) {
      Object.assign(labels, cached.crumbs || {});
      (cached.entries || []).forEach(x => { if (x.label) labels[x.path] = x.label; });
      drawBar();
      renderList(cached.entries);
    } else {
      list.innerHTML = `<div class="fp-empty">加载中…</div>`;
    }
    try {
      const r = await GET('/api/drive/list?path=' + encodeURIComponent(p));
      const syncingItems = (DV.cache[p]?.entries || []).filter(x => x._syncing && !r.entries.some(y => y.path === x.path));
      const merged = syncingItems.length ? [...syncingItems, ...r.entries] : r.entries;
      DV.cache[p] = { entries: merged, crumbs: r.crumbs || {}, ts: Date.now() };
      if (cur !== p || !d.el.isConnected) return;
      Object.assign(labels, r.crumbs || {});
      merged.forEach(x => { if (x.label) labels[x.path] = x.label; });
      drawBar();
      renderList(merged);
    } catch (err) {
      if (!cached && cur === p && d.el.isConnected) list.innerHTML = `<div class="fp-empty" style="color:var(--red)">${esc(err.message)}</div>`;
    }
  };
  $('#fp-mk', d.el).onclick = () => DV.promptMkdir(cur, () => { if (DV.cache[cur]) renderList(DV.cache[cur].entries); });
  $('#fp-ok', d.el).onclick = () => {
    const dest = cur;
    d.close();
    transferEntries(isMove ? items.filter(e => parentOf(e.path) !== dest) : items, mode, dest);
  };
  load(cur);
}
function drawExtra() {
  const box = $('#dv-extra'); if (!box) return;
  const s = S.storage;
  if (!s || !s.configured || DV.path || !(s.jobs || []).length) { box.innerHTML = ''; return; }
  const max = Math.max(...s.jobs.map(j => j.bytes), 1);
  const colorOf = (j) => { const i = s.agents.findIndex(a => a.key === j.group); return PAL[(i < 0 ? 7 : i) % PAL.length]; };
  box.innerHTML = `<div class="grid g2" style="margin-top:0">
    <div><div class="sec-t"><h2>按任务占用</h2><span class="aside">${s.snapshots} 个快照 · ${s.files} 个文件</span></div>
      <div class="list">${s.jobs.slice(0, 8).map(j => `<div class="usage-row"><span class="dot" style="background:${colorOf(j)}"></span><div style="width:34%;min-width:0"><div class="ell" style="font-weight:500;font-size:var(--fs-base)">${esc(j.name)}</div><div class="xs faint">${j.files} 个文件</div></div><div class="ub"><i style="width:${j.bytes / max * 100}%;background:${colorOf(j)}"></i></div><span class="small num" style="width:70px;text-align:right">${bytes(j.bytes)}</span></div>`).join('')}</div></div>
    <div><div class="sec-t"><h2>最大的快照</h2>${s.trashed ? `<span class="aside">回收站 ${bytes(s.trashed)}</span>` : ''}</div>
      <div class="list">${s.largest.map(f => `<div class="li go" data-lp="${esc(f.path)}"><div class="lead-ic">${DOC(f.name, 26)}</div><div class="grow"><div class="t ell" style="font-size:var(--fs-base)">${esc(f.name)}</div><div class="s">${fmt(f.mtime)}</div></div><span class="small num">${bytes(f.size)}</span></div>`).join('')}</div></div>
  </div>`;
  $$('[data-lp]', box).forEach(n => n.onclick = () => { const p = n.dataset.lp; const dir = p.split('/').slice(0, -1).join('/'); DV.pendingSel = p; go('#/drive' + (dir ? '/' + encodeURIComponent(dir) : '')); });
}

// ================= trash =================
async function pageTrash(el) {
  let data = await GET('/api/trash');
  const draw = () => {
    const items = data.items || [];
    const days = data.trash_days || 14;
    const presets = [7, 14, 30, 90];
    const leftText = (exp) => {
      if (!valid(exp)) return '';
      const d = Math.ceil((new Date(exp) - Date.now()) / 86400000);
      return d <= 0 ? '即将自动清理' : `${d} 天后自动清理`;
    };
    el.innerHTML = `<div class="page">
      <div class="ph"><div><h1>回收站</h1><div class="sub">删除的文件默认保留 ${days} 天，到期后自动彻底清理</div></div>
        <div class="acts">${items.length ? `<button class="btn red" id="tr-empty">${icon('trash', 15)}清空回收站</button>` : ''}</div></div>
      <div class="card pad" style="margin-bottom:20px">
        <div class="row wrap" style="gap:12px">
          <div class="grow" style="min-width:200px"><div style="font-weight:600">自动清理保留时长</div><div class="xs muted">新移入回收站的文件将保留设定天数</div></div>
          <div class="seg" id="tr-pre">${presets.map(n => `<button type="button" data-d="${n}" class="${days === n ? 'on' : ''}">${n} 天</button>`).join('')}</div>
          <div class="row" style="gap:6px"><input class="inp num" id="tr-days" type="number" min="1" max="3650" value="${days}" style="width:76px;text-align:center"><span class="small muted">天</span><button class="btn sm pri" id="tr-save">保存</button></div>
        </div>
      </div>
      ${items.length ? `<div class="list">${items.map(it => `<div class="li">
        <div class="lead-ic">${it.dir ? FOLDER(28) : DOC(it.name, 26)}</div>
        <div class="grow">
          <div class="t ell">${esc(it.name)}${it.replaced ? ` <span class="pill orange">${it.dir ? '被替换的文件' : '被同名文件替换'}</span>` : ''}</div>
          <div class="s ell">原位置 ${esc(it.orig_path)}${it.size > 0 ? ' · ' + bytes(it.size) : ''} · ${leftText(it.expires_at)}</div>
        </div>
        <div class="end">
          <button class="btn sm" data-tr-res="${esc(it.id)}">${icon('restore', 13)}恢复</button>
          <button class="iconbtn sm" title="彻底删除" data-tr-del="${esc(it.id)}">${icon('trash', 15)}</button>
        </div></div>`).join('')}</div>` :
      `<div class="card empty"><div class="art">${ficon('archive', 28)}</div><h4>回收站是空的</h4><p>在云盘删除的文件会暂存在这里，保留期内随时可以恢复。</p></div>`}
    </div>`;
    const saveDays = async (n, btn) => {
      n = Math.max(1, Math.min(3650, parseInt(n, 10) || 14));
      try { await busy(btn, () => api('PUT', '/api/settings', { trash_days: n })); data.trash_days = n; toast(`回收站保留时长已设为 ${n} 天`); draw(); }
      catch (e) { toast(e.message, 'error'); }
    };
    $$('#tr-pre button').forEach(b => b.onclick = () => saveDays(b.dataset.d));
    $('#tr-save').onclick = (e) => saveDays($('#tr-days').value, e.currentTarget);
    const emp = $('#tr-empty');
    if (emp) emp.onclick = async (e) => {
      if (!await confirmDlg({ title: '清空回收站？', body: `将永久删除回收站中的全部 ${items.length} 个项目，无法恢复。`, ok: '清空', danger: true })) return;
      try { await busy(e.currentTarget, () => api('POST', '/api/trash/empty')); data.items = []; toast('回收站已清空'); draw(); GET('/api/overview').then(updateTop).catch(() => {}); }
      catch (err) { toast(err.message, 'error'); }
    };
    $$('[data-tr-res]').forEach(b => b.onclick = async () => {
      const it = data.items.find(x => x.id === b.dataset.trRes);
      try {
        const r = await busy(b, () => fileOp(`/api/trash/${it.id}/restore`, {}, it.name));
        if (!r) return;
        DV.cache = {};
        toast(r.path === it.orig_path ? '已恢复到原位置' : `已恢复为「${r.path.split('/').pop()}」`);
        data = await GET('/api/trash').catch(() => ({ ...data, items: data.items.filter(x => x !== it) })); // replacing puts another one here
        draw(); S.storage = null; GET('/api/overview').then(updateTop).catch(() => {}); }
      catch (err) { toast(err.message, 'error'); }
    });
    $$('[data-tr-del]').forEach(b => b.onclick = async () => {
      if (!await confirmDlg({ title: '彻底删除？', body: '此操作会永久删除该文件，无法恢复。', ok: '彻底删除', danger: true })) return;
      try { await api('DELETE', `/api/trash/${b.dataset.trDel}`); data.items = data.items.filter(x => x.id !== b.dataset.trDel); toast('已彻底删除'); draw(); S.storage = null; GET('/api/overview').then(updateTop).catch(() => {}); }
      catch (err) { toast(err.message, 'error'); }
    });
  };
  draw();
}

// ================= agents =================
function agentState(a) {
  if (!valid(a.last_seen)) return '<span class="pill orange">等待安装</span>';
  if (a.running) return '<span class="pill blue">备份中</span>';
  return a.online ? '<span class="pill green">在线</span>' : '<span class="pill">离线</span>';
}
const avatar = (name, size = 36) => `<span class="avatar" style="width:${size}px;height:${size}px;border-radius:${size * .28}px;font-size:${size * .42}px;background:${hashColor(name)}">${esc(initial(name))}</span>`;
function diskBar(a) {
  if (!a.disk_size) return '';
  const used = (a.disk_size - a.disk_free) / a.disk_size * 100;
  return `<div style="width:120px"><div class="xs faint">${bytes(a.disk_free)} 可用</div><div class="mbar ${used > 90 ? 'err' : used > 75 ? 'warn' : ''}"><i style="width:${used.toFixed(0)}%"></i></div></div>`;
}
const shortOS = (os) => (os || '—').replace(/ GNU\/Linux| LTS|\(.*?\)/g, '').trim();

async function pageAgents(el) {
  let lastSig = '';
  const draw = (agents, silent = false) => {
    const sig = JSON.stringify(agents);
    if (silent && sig === lastSig) return;
    lastSig = sig;
    el.innerHTML = `<div class="page${silent ? ' no-anim' : ''}">
      <div class="ph"><div><h1>服务器</h1><div class="sub">${agents.length ? `${agents.filter(a => a.online).length} 台在线，共 ${agents.length} 台 · ` : ''}Agent 主动连接面板，无需开放端口</div>${agents.some(a => oldAgent(a)) ? `<div class="small" style="color:var(--orange);margin-top:6px">${agents.filter(a => oldAgent(a)).map(a => esc(a.name)).join('、')} 的 Agent 不是最新版本，请在这些服务器上重新运行安装命令</div>` : ''}</div>
        <div class="acts"><button class="btn pri" onclick="GB.addAgent()">${icon('plus', 15, '', 2.2)}添加服务器</button></div></div>
      ${agents.length ? `<div class="list">${agents.map(a => `<div class="li go ind" onclick="GB.go('#/agents/${a.id}')" style="min-height:66px">${avatar(a.name)}
          <div class="grow"><div class="t ell">${esc(a.name)}</div><div class="s ell">${esc(a.hostname || '尚未连接')}${a.os ? ' · ' + esc(shortOS(a.os)) : ''}</div></div>
          <div class="end"><span class="hide-m">${diskBar(a)}</span><span class="small faint hide-m">${a.job_count} 个任务</span>${agentState(a)}${icon('right', 15, 'chev', 2.2)}</div></div>`).join('')}</div>` :
      `<div class="card empty"><div class="art">${ficon('server', 28)}</div><h4>还没有服务器</h4><p>在任意 Linux 服务器（x86_64 / ARM64，systemd）上运行一行命令即可接入。</p><button class="btn pri" onclick="GB.addAgent()">添加第一台服务器</button></div>`}
    </div>`;
  };
  draw(await GET('/api/agents'));
  setRefresh(async () => { try { const a = await GET('/api/agents'); if (here() === '/agents' && !layers.length) draw(a, true); } catch (e) {} }, 6000, el);
}

GB.addAgent = () => {
  const d = sheet({
    title: '添加服务器', sub: '起个好认的名字，下一步复制安装命令',
    body: `<div class="field"><input class="inp" id="ag-n" placeholder="例如 东京 Web 01" maxlength="40" autofocus style="height:44px;font-size:var(--fs-lg)"></div>`,
    foot: `<button class="btn gray" data-close>取消</button><button class="btn pri" id="ag-ok">继续</button>`,
  });
  const create = async () => {
    const name = $('#ag-n', d.el).value.trim();
    if (!name) { const i = $('#ag-n', d.el); i.classList.remove('shake'); void i.offsetWidth; i.classList.add('shake'); return i.focus(); }
    const res = await busy($('#ag-ok', d.el), () => api('POST', '/api/agents', { name })).catch(e => toast(e.message, 'error'));
    if (!res) return;
    d.close(); setTimeout(() => showInstall(res.agent, res.install_cmd, true), 160);
  };
  $('#ag-ok', d.el).onclick = create;
  $('#ag-n', d.el).onkeydown = (e) => { if (e.key === 'Enter') { e.preventDefault(); create(); } };
};

function showInstall(agent, cmd, wait) {
  let timer;
  const d = sheet({
    title: `安装到「${esc(agent.name)}」`, size: 'lg', sub: '用 root 登录这台服务器，运行下面这一行',
    body: `<div class="code"><span class="p">$ </span>${esc(cmd)}<button class="iconbtn cp" id="cp" title="复制">${icon('copy', 15)}</button></div>
      <div class="note info" style="margin-top:14px">${icon('lock', 16)}<div>命令里带有这台服务器专属的令牌，请不要公开；泄露后可以在服务器详情页重新生成。脚本会自动安装 rclone、zstd 并注册 systemd 服务。</div></div>
      ${wait ? `<div class="waiting" id="wt" style="margin-top:14px"><span class="radar">${icon('server', 16)}</span><div><b>等待连接…</b><div class="small muted">运行命令后通常 10 秒内连上</div></div></div>` : ''}
      <details class="more" style="margin-top:16px"><summary>${icon('right', 14, '', 2.2)}手动安装与卸载</summary>
        <div class="small muted" style="line-height:1.9">下载 <code>${esc(location.origin)}/dl/gbackup-agent-linux-amd64</code>（或 arm64）到 <code>/usr/local/bin/gbackup-agent</code>，然后运行<br>
        <code>gbackup-agent install --server ${esc(location.origin)} --token ${esc(agent.token || '…')}</code><br>查看日志 <code>journalctl -u gbackup-agent -f</code> · 卸载 <code>gbackup-agent uninstall</code></div></details>`,
    foot: `<button class="btn gray" data-close>${wait ? '稍后' : '完成'}</button>${wait ? `<button class="btn pri" id="nx" disabled>为它创建备份任务</button>` : ''}`,
    onClose: () => clearInterval(timer),
  });
  $('#cp', d.el).onclick = () => copyText(cmd);
  if (!wait) return;
  $('#nx', d.el).onclick = () => { d.close(); setTimeout(() => GB.editJob(null, { agent_id: agent.id }), 160); };
  timer = setInterval(async () => {
    try {
      const r = await GET('/api/agents/' + agent.id);
      if (!r.agent.online) return;
      clearInterval(timer);
      const w = $('#wt', d.el); w.classList.add('ok');
      w.innerHTML = `<span class="radar">${icon('check', 18, '', 2.6)}</span><div><b>已连接</b><div class="small muted">${esc(r.agent.hostname)} · ${esc(shortOS(r.agent.os))} · ${esc(r.agent.arch)}</div></div>`;
      $('#nx', d.el).disabled = false;
      toast(`${agent.name} 已上线`);
    } catch (e) {}
  }, 2000);
}

async function pageAgent(el, id) {
  let lastSig = '';
  const draw = (d, silent = false) => {
    const sig = JSON.stringify(d);
    if (silent && sig === lastSig) return;
    lastSig = sig;
    const a = d.agent;
    const kv = (k, v) => `<div class="kv"><span class="k">${k}</span><span class="v">${v}</span></div>`;
    el.innerHTML = `<div class="page${silent ? ' no-anim' : ''}">
      <a class="back" href="#/agents">${icon('left', 18, '', 2.4)}服务器</a>
      <div class="ph"><div class="row" style="gap:16px">${avatar(a.name, 60)}<div><h1>${esc(a.name)}</h1><div class="sub">${agentState(a)}<span>${esc(a.hostname || '尚未连接')}</span></div></div></div>
        <div class="acts"><button class="btn" onclick="GB.renameAgent('${a.id}')">重命名</button><button class="btn" onclick="GB.agentInstall('${a.id}')">${icon('term', 15)}安装命令</button><button class="btn pri" onclick="GB.editJob(null,{agent_id:'${a.id}'})">${icon('plus', 15, '', 2.2)}新建任务</button></div></div>
      ${!a.rclone && valid(a.last_seen) ? `<div class="note err" style="margin-bottom:16px">${icon('alert', 16)}<div>没有检测到 rclone，备份会失败。运行 <code>curl https://rclone.org/install.sh | sudo bash</code></div></div>` : ''}
      <div class="grid g2">
        <div><div class="list-h">信息</div><div class="list">${kv('IP 地址', esc(a.ip || '—'))}${kv('系统', esc(shortOS(a.os)))}${kv('内核', esc(a.kernel || '—'))}${kv('架构', esc(a.arch || '—'))}${kv('最后心跳', ago(a.last_seen))}</div></div>
        <div><div class="list-h">软件与存储</div><div class="list">${kv('Agent 版本', esc(a.version || '—'))}${kv('rclone', esc(a.rclone || '未安装'))}${kv('根分区', a.disk_size ? `${bytes(a.disk_free)} 可用，共 ${bytes(a.disk_size)}` : '—')}<div class="kv"><span class="k">工具</span><span class="v"><span class="tags" style="justify-content:flex-end">${(a.tools || []).filter(t => !['tar', 'gzip'].includes(t)).map(t => `<span class="tag">${esc(t)}</span>`).join('') || '—'}</span></span></div></div></div>
      </div>
      <div class="sec-t"><h2>备份任务</h2><span class="aside">${d.jobs.length} 个</span></div>
      ${d.jobs.length ? jobsList(d.jobs, false) : `<div class="card empty mini"><p>这台服务器还没有备份任务</p></div>`}
      <div class="sec-t"><h2>最近运行</h2></div>
      ${d.runs.length ? `<div class="list">${d.runs.slice(0, 8).map(runRow).join('')}</div>` : `<div class="card empty mini"><p>暂无记录</p></div>`}
      <div class="sec-t"><h2>管理</h2></div>
      <div class="list">
        <div class="li go" onclick="GB.rotateToken('${a.id}')"><div class="grow"><div class="t" style="color:var(--blue)">重新生成令牌</div><div class="s">旧令牌立即失效，需要用新命令重新安装</div></div>${icon('right', 15, 'chev', 2.2)}</div>
        <div class="li go" onclick="GB.deleteAgent(${jsArg(a.id)},${jsArg(a.name)})"><div class="grow"><div class="t" style="color:var(--red)">删除服务器</div><div class="s">同时删除 ${d.jobs.length} 个任务配置，云盘里的快照会保留</div></div>${icon('right', 15, 'chev', 2.2)}</div>
      </div>
    </div>`;
  };
  draw(await GET('/api/agents/' + id));
  setRefresh(async () => { try { const d = await GET('/api/agents/' + id); if (here() === '/agents/' + id && !layers.length) draw(d, true); } catch (e) {} }, 8000, el);
}
GB.agentInstall = async (id) => { const d = await GET('/api/agents/' + id); showInstall(d.agent, d.install_cmd, !d.agent.online); };
GB.renameAgent = async (id) => {
  const r = await GET('/api/agents/' + id);
  const d = sheet({ title: '重命名', body: `<input class="inp" id="rn" value="${esc(r.agent.name)}" maxlength="40" autofocus style="height:44px;font-size:var(--fs-lg)">`, foot: `<button class="btn gray" data-close>取消</button><button class="btn pri" id="rn-ok">完成</button>` });
  const save = async () => { try { await api('PATCH', '/api/agents/' + id, { name: $('#rn', d.el).value }); d.close(); toast('已重命名'); router(); } catch (e) { toast(e.message, 'error'); } };
  $('#rn-ok', d.el).onclick = save; $('#rn', d.el).onkeydown = (e) => e.key === 'Enter' && save();
};
GB.rotateToken = async (id) => {
  if (!await confirmDlg({ title: '重新生成令牌？', body: '旧令牌会立即失效，这台服务器上的 Agent 会断开，直到用新命令重新安装。', ok: '重新生成', danger: true })) return;
  const r = await api('POST', `/api/agents/${id}/token`);
  const d = await GET('/api/agents/' + id);
  setTimeout(() => showInstall(d.agent, r.install_cmd, true), 200);
};
GB.deleteAgent = async (id, name) => {
  if (!await confirmDlg({ title: '删除这台服务器？', body: `<b>${esc(name)}</b> 和它的任务配置会被删除，云盘里的快照会保留。之后记得在服务器上运行 <code>gbackup-agent uninstall</code>。`, ok: '删除', danger: true, requireText: name })) return;
  await api('DELETE', '/api/agents/' + id); toast('已删除'); go('#/agents');
};

// ================= jobs =================
function jobsList(jobs, showAgent = true) {
  return `<div class="list">${jobs.map(j => `<div class="li go ind" onclick="GB.go('#/jobs/${j.id}')" style="min-height:66px">
    <span class="avatar" style="background:${j.enabled ? (j.db_type ? 'var(--purple)' : 'var(--blue)') : 'var(--label-4)'}">${ficon(j.db_type ? 'db' : 'archive', 18)}</span>
    <div class="grow"><div class="t ell">${esc(j.name)}</div><div class="s ell">${showAgent ? esc(j.agent_name) + ' · ' : ''}${j.enabled ? sched(j.schedule) : '已暂停'}${j.last_size ? ' · ' + bytes(j.last_size) : ''}</div></div>
    <div class="end"><span class="hide-m">${j.active ? st(j.active) : j.last_status ? st(j.last_status, (STATUS[j.last_status]) + ' · ' + ago(j.last_run)) : '<span class="small faint">从未运行</span>'}</span>
      <button class="btn sm" ${j.active ? 'disabled' : ''} onclick="event.stopPropagation();GB.runJob('${j.id}',this)">${icon('play', 12)}备份</button>${icon('right', 15, 'chev', 2.2)}</div></div>`).join('')}</div>`;
}
async function pageJobs(el) {
  let q = '', jobs = [], lastSig = '';
  const draw = (silent = false) => {
    const sig = q + '\0' + JSON.stringify(jobs);
    if (silent && sig === lastSig) return;
    lastSig = sig;
    const list = jobs.filter(j => !q || (j.name + j.agent_name + (j.paths || []).join(' ')).toLowerCase().includes(q.toLowerCase()));
    el.innerHTML = `<div class="page${silent ? ' no-anim' : ''}">
      <div class="ph"><div><h1>备份任务</h1><div class="sub">${jobs.length} 个任务 · ${jobs.filter(j => j.enabled).length} 个按计划运行</div></div>
        <div class="acts">${jobs.length > 3 ? `<div class="search hide-m" style="width:220px">${icon('search', 15)}<input class="inp" id="jq" placeholder="搜索" value="${esc(q)}"></div>` : ''}
          <button class="btn pri" onclick="GB.editJob()">${icon('plus', 15, '', 2.2)}新建任务</button></div></div>
      ${jobs.length ? (list.length ? jobsList(list) : '<div class="card empty mini"><p>没有匹配的任务</p></div>') :
      `<div class="card empty"><div class="art">${ficon('archive', 28)}</div><h4>创建第一个备份任务</h4><p>选服务器、勾选目录或数据库、定好计划。也可以让右下角的助手帮你设计。</p><button class="btn pri" onclick="GB.editJob()">新建任务</button></div>`}
    </div>`;
    const inp = $('#jq');
    if (inp) inp.oninput = (e) => { q = e.target.value; const p = e.target.selectionStart; draw(); const n = $('#jq'); n.focus(); n.setSelectionRange(p, p); };
  };
  jobs = await GET('/api/jobs'); draw();
  setRefresh(async () => { try { jobs = await GET('/api/jobs'); if (here() === '/jobs' && !layers.length && document.activeElement?.id !== 'jq') draw(true); } catch (e) {} }, 6000, el);
}
GB.runJob = async (id, btn) => {
  try { const run = await busy(btn, () => api('POST', `/api/jobs/${id}/run`)); GB.showRun(run.id); }
  catch (e) { toast(e.message, 'error'); }
};

GB.snapMenu = (e, id, folder, name, size) => ctxMenu(e.clientX, e.clientY, [
  { icon: 'share', label: '分享链接', run: () => GB.shareFile(folder + '/' + name, name, size) },
  { icon: 'download', label: '下载', run: () => download(snapDl(id, name), name, size) },
  '-',
  { icon: 'trash', label: '删除', danger: true, run: () => GB.deleteSnap(id, name) },
]);
async function pageJob(el, id) {
  let tab = 'snaps', snaps = null, snapErr = null, data;
  const loadSnaps = async () => { snaps = null; snapErr = null; drawTab(); try { snaps = await GET(`/api/jobs/${id}/snapshots`); } catch (e) { snapErr = e.message; } drawTab(); };
  const drawTab = () => {
    const box = $('#tb'); if (!box) return;
    $$('#tabs button').forEach(b => b.classList.toggle('on', b.dataset.t === tab));
    const j = data.job;
    if (tab === 'snaps') {
      if (snapErr) box.innerHTML = `<div class="note err">${ficon('alert', 16)}<div>${esc(snapErr)}</div></div>`;
      else if (!snaps) box.innerHTML = `<div class="list">${[1, 2, 3].map(() => `<div class="li"><div class="sk" style="width:30px;height:36px"></div><div class="grow"><div class="sk" style="width:50%"></div><div class="sk" style="width:25%;margin-top:6px;height:10px"></div></div></div>`).join('')}</div>`;
      else if (!snaps.length) box.innerHTML = `<div class="card empty mini"><p>云盘里还没有快照，运行一次就有了</p></div>`;
      else box.innerHTML = `<div class="list">${snaps.map((s, i) => `<div class="li"><div class="lead-ic">${DOC(s.name, 26)}</div>
          <div class="grow" title="${esc(s.name)}">${(() => { const p = snapParts(s.name); return p ? `<div class="t ell">${p.when}</div><div class="s ell">${bytes(s.size)} · ${esc(p.ext)}${s.encrypted ? ' · 已加密' : ''}</div>` : `<div class="t ell">${esc(s.name)}</div><div class="s">${fmt(s.mtime, true)} · ${bytes(s.size)}</div>`; })()}</div>
          <div class="end">${i === 0 ? '<span class="pill green hide-m">最新</span>' : ''}<button class="btn sm" onclick="GB.restore(${jsArg(id)},${jsArg(s.name)})">${icon('restore', 13)}还原</button>
            <button class="iconbtn sm only-m" title="更多" onclick="event.stopPropagation();GB.snapMenu(event,${jsArg(id)},${jsArg(j.folder)},${jsArg(s.name)},${s.size || 0})">${icon('more', 18)}</button>
            <button class="iconbtn sm hide-m" title="分享链接" onclick="GB.shareFile(${jsArg(j.folder + '/' + s.name)},${jsArg(s.name)},${s.size || 0})">${icon('share', 16)}</button>
            <a class="iconbtn sm hide-m" title="下载" ${dlAttrs(snapDl(id, s.name), s.name, s.size)}>${icon('download', 16)}</a>
            <button class="iconbtn sm hide-m" title="删除" onclick="GB.deleteSnap(${jsArg(id)},${jsArg(s.name)})">${icon('trash', 16)}</button></div></div>`).join('')}</div>
        <div class="list-f">${snaps.length} 份 · 合计 ${bytes(snaps.reduce((a, s) => a + s.size, 0))} · 保留最近 ${j.keep_last} 份 · <a class="link" href="#/drive/${encodeURIComponent(j.folder)}">在云盘中查看</a></div>`;
    } else if (tab === 'runs') {
      box.innerHTML = data.runs.length ? `<div class="list">${data.runs.map(runRow).join('')}</div>` : '<div class="card empty mini"><p>还没有运行记录</p></div>';
    } else {
      const kv = (k, v) => `<div class="kv"><span class="k">${k}</span><span class="v">${v}</span></div>`;
      box.innerHTML = `<div class="stack">
        <div><div class="list-h">备份路径</div><div class="card pad" style="padding:14px 16px"><div class="tags">${(j.paths || []).map(p => `<span class="tag">${esc(p)}</span>`).join('') || '<span class="faint">—</span>'}</div>${(j.excludes || []).length ? `<div class="xs faint" style="margin:12px 0 6px">排除</div><div class="tags">${j.excludes.map(p => `<span class="tag" style="opacity:.75">${esc(p)}</span>`).join('')}</div>` : ''}</div></div>
        <div class="grid g2"><div class="list">${kv('计划', sched(j.schedule))}${kv('保留', j.keep_last + ' 份')}${kv('压缩', j.compression)}</div>
          <div class="list">${kv('加密', j.encrypt ? 'AES-256' : '关闭')}${kv('数据库', ({ '': '无', mysql: 'MySQL', postgres: 'PostgreSQL', custom: '自定义命令' }[j.db_type || '']) + (j.db_names ? ' · ' + esc(j.db_names) : ''))}${kv('限速', esc(j.bwlimit || '不限'))}</div></div>
        ${j.pre_cmd ? `<div><div class="list-h">备份前执行</div><div class="code" style="padding-right:16px">${esc(j.pre_cmd)}</div></div>` : ''}
        ${j.post_cmd ? `<div><div class="list-h">备份后执行</div><div class="code" style="padding-right:16px">${esc(j.post_cmd)}</div></div>` : ''}
      </div>`;
    }
  };
  let lastSig = '';
  const draw = (silent = false) => {
    const sig = JSON.stringify(data);
    if (silent && sig === lastSig) return;
    lastSig = sig;
    const j = data.job;
    const sch = j.enabled && j.schedule.kind !== 'manual';
    el.innerHTML = `<div class="page${silent ? ' no-anim' : ''}">
      <a class="back" href="#/jobs">${icon('left', 18, '', 2.4)}备份任务</a>
      <div class="ph"><div><h1>${esc(j.name)}</h1><div class="sub"><a class="link row" style="gap:6px" href="#/agents/${j.agent_id}"><span class="dot ${j.agent_online ? 'on' : 'off'}"></span>${esc(j.agent_name)}</a><span>·</span>${j.enabled ? sched(j.schedule) : '<span style="color:var(--orange)">计划已暂停</span>'}</div></div>
        <div class="acts">
          <label class="row small" style="gap:8px;cursor:pointer;margin-right:6px">定时<span class="switch"><input type="checkbox" id="en" ${j.enabled ? 'checked' : ''}><span></span></span></label>
          <button class="btn" onclick="GB.editJob('${j.id}')">编辑</button>
          <button class="iconbtn" onclick="GB.deleteJob(${jsArg(j.id)},${jsArg(j.name)})" title="删除任务">${icon('trash', 17)}</button>
          <button class="btn pri" ${j.active ? 'disabled' : ''} onclick="GB.runJob('${j.id}',this)">${j.active ? `<span class="spin"></span>${STATUS[j.active]}` : icon('play', 13) + '立即备份'}</button>
        </div></div>
      <div class="grid g4">
        <div class="card pad stat"><div class="k">上次运行</div><div class="v" style="font-size:var(--fs-xl)">${j.last_status ? st(j.last_status) : '<span class="faint">从未</span>'}</div><div class="f">${ago(j.last_run)}</div></div>
        <div class="card pad stat"><div class="k">最新快照</div><div class="v" style="font-size:var(--fs-2xl)">${j.last_size ? bytes(j.last_size) : '—'}</div><div class="f">${j.compression}${j.encrypt ? ' · 已加密' : ''}</div></div>
        <div class="card pad stat"><div class="k">下次运行</div><div class="v" style="font-size:var(--fs-2xl)">${sch ? hm(j.next_run) : '—'}</div><div class="f">${sch ? dayLabel(j.next_run) + ' · ' + until(j.next_run) : '仅手动'}</div></div>
        <div class="card pad stat"><div class="k">保留</div><div class="v" style="font-size:var(--fs-2xl)">${j.keep_last}<small>份</small></div><div class="f">更早的自动删除</div></div>
      </div>
      <div class="row" style="margin:30px 0 14px"><div class="seg" id="tabs"><button data-t="snaps">云端快照</button><button data-t="runs">运行记录</button><button data-t="cfg">配置</button></div><span class="grow"></span><button class="iconbtn" id="rs" title="刷新">${icon('refresh', 16)}</button></div>
      <div id="tb"></div>
    </div>`;
    $$('#tabs button').forEach(b => b.onclick = () => { tab = b.dataset.t; drawTab(); });
    $('#rs').onclick = loadSnaps;
    $('#en').onchange = async (e) => {
      try { await api('PUT', '/api/jobs/' + id, { ...data.job, enabled: e.target.checked }); toast(e.target.checked ? '计划已启用' : '计划已暂停'); data = await GET('/api/jobs/' + id); draw(); }
      catch (err) { toast(err.message, 'error'); e.target.checked = !e.target.checked; }
    };
    drawTab();
  };
  data = await GET('/api/jobs/' + id);
  draw(); loadSnaps();
  let was = data.job.active;
  setRefresh(async () => {
    try { const d = await GET('/api/jobs/' + id); if (here() !== '/jobs/' + id || layers.length) return; data = d; draw(true); if (was && !d.job.active) loadSnaps(); was = d.job.active; } catch (e) {}
  }, 5000, el);
}
GB.deleteJob = async (id, name) => {
  if (!await confirmDlg({ title: '删除这个任务？', body: `<b>${esc(name)}</b> 的配置会被删除，云盘里已有的快照会保留。`, ok: '删除', danger: true })) return;
  await api('DELETE', '/api/jobs/' + id); toast('任务已删除'); go('#/jobs');
};
GB.deleteSnap = async (id, name) => {
  if (!await confirmDlg({ title: '删除这个快照？', body: `<span class="mono">${esc(name)}</span><br>永久删除，无法恢复。`, ok: '删除', danger: true })) return;
  try { await api('DELETE', `/api/jobs/${id}/snapshots/${encodeURIComponent(name)}`); toast('快照已删除'); S.storage = null; router(); } catch (e) { toast(e.message, 'error'); }
};

GB.restore = async (jobId, snap, preset = {}) => {
  const [agents, jd] = await Promise.all([GET('/api/agents'), GET('/api/jobs/' + jobId)]);
  const def = preset.target && preset.target !== '/' ? preset.target : `/root/gbackup-restore/${snap.replace(/\.tar.*$/, '')}`;
  let mode = preset.target === '/' ? 'inplace' : 'new';
  const target = preset.agent_id || jd.job.agent_id;
  const d = sheet({
    title: '还原快照', sub: `<span class="mono">${esc(snap)}</span>`, size: 'md', gray: true,
    body: `<div class="group"><div class="list-h">还原到</div><div class="box"><select class="sel" id="r-ag">${agents.map(a => `<option value="${a.id}" ${a.id === target ? 'selected' : ''}>${esc(a.name)}${a.online ? '' : '（离线）'}${a.id === jd.job.agent_id ? ' · 原服务器' : ''}</option>`).join('')}</select><div class="help" style="margin-top:8px">可以还原到另一台服务器，用于迁移或灾难恢复。</div></div></div>
      <div class="group"><div class="list-h">方式</div><div class="box stack" style="gap:12px">
        <div class="seg" id="r-m"><button data-v="new">解压到新目录</button><button data-v="inplace">覆盖原位置</button></div>
        <div id="r-tf" class="field"><input class="inp mono" id="r-t" value="${esc(def)}"><div class="help">按原路径结构解压，例如 /etc/nginx 会出现在 ${esc(def)}/etc/nginx。</div></div>
        <div class="note err" id="r-w">${icon('alert', 16)}<div>文件会直接解压到 <code>/</code>，覆盖服务器上的同名文件。建议先停止相关服务。</div></div>
      </div></div>`,
    foot: `<button class="btn gray" data-close>取消</button><button class="btn pri" id="r-go">开始还原</button>`,
  });
  const setMode = (v) => {
    mode = v;
    $$('#r-m button', d.el).forEach(x => x.classList.toggle('on', x.dataset.v === v));
    $('#r-tf', d.el).style.display = v === 'new' ? '' : 'none';
    $('#r-w', d.el).style.display = v === 'new' ? 'none' : '';
    $('#r-go', d.el).className = 'btn ' + (v === 'new' ? 'pri' : 'solid-red');
  };
  $$('#r-m button', d.el).forEach(b => b.onclick = () => setMode(b.dataset.v));
  setMode(mode);
  $('#r-go', d.el).onclick = async () => {
    const t = mode === 'new' ? $('#r-t', d.el).value.trim() : '/';
    if (mode === 'inplace' && !await confirmDlg({ title: '确认覆盖原位置？', body: '文件会解压到 <code>/</code> 并覆盖现有文件。', ok: '覆盖', danger: true, requireText: '覆盖' })) return;
    try { const run = await busy($('#r-go', d.el), () => api('POST', `/api/jobs/${jobId}/restore`, { snapshot: snap, agent_id: $('#r-ag', d.el).value, target: t })); d.close(); setTimeout(() => GB.showRun(run.id), 160); }
    catch (e) { toast(e.message, 'error'); }
  };
};

// ================= job editor =================
const PATH_PRESETS = ['/etc', '/root', '/home', '/var/www', '/opt', '/srv', '/var/lib/docker/volumes'];
const EXCL_PRESETS = ['*.log', 'node_modules', '.cache', '.git', '*.tmp', '__pycache__', '*.sock', 'cache'];

GB.editJob = async (id, preset = {}) => {
  const [agents, settings] = await Promise.all([GET('/api/agents'), GET('/api/settings')]);
  if (!agents.length) {
    if (await confirmDlg({ title: '还没有服务器', body: '创建备份任务前需要先在服务器上安装 Agent。', ok: '添加服务器' })) setTimeout(GB.addAgent, 200);
    return;
  }
  const base = id ? (await GET('/api/jobs/' + id)).job : {
    name: '', agent_id: (agents.find(a => a.online) || agents[0]).id, paths: [], excludes: ['*.log', 'node_modules', '.cache'],
    compression: 'zstd', encrypt: false, keep_last: 7, db_type: '', db_names: '', db_args: '', pre_cmd: '', post_cmd: '', bwlimit: '',
    schedule: { kind: 'daily', every: 6, time: '03:30', weekday: 0 }, enabled: true,
  };
  const s = JSON.parse(JSON.stringify(base));
  const { schedule: ps, ...rest } = preset;
  Object.assign(s, rest);
  if (ps) s.schedule = { ...s.schedule, ...ps };
  s.paths = s.paths || []; s.excludes = s.excludes || [];
  const fromAI = Object.keys(preset).some(k => k !== 'agent_id');
  const seg = (name, opts, val) => `<div class="seg">${opts.map(([v, l]) => `<button type="button" data-seg="${name}" data-v="${v}" class="${String(val) === String(v) ? 'on' : ''}">${l}</button>`).join('')}</div>`;
  const d = sheet({
    title: id ? '编辑任务' : '新建备份任务', size: 'lg', gray: true,
    sub: fromAI ? '已按助手的建议填好，检查后保存' : (id ? esc(base.name) : '选择要备份的内容和时间'),
    body: `
      <div class="group"><div class="list-h">基本</div><div class="box f2">
        <div class="field"><label>名称</label><input class="inp" id="f-name" value="${esc(s.name)}" placeholder="例如 网站与配置" maxlength="40" ${fromAI ? '' : 'autofocus'}></div>
        <div class="field"><label>服务器</label><select class="sel" id="f-agent" ${id ? 'disabled' : ''}>${agents.map(a => `<option value="${a.id}" ${a.id === s.agent_id ? 'selected' : ''}>${esc(a.name)}${a.online ? '' : '（离线）'}</option>`).join('')}</select></div>
      </div></div>
      <div class="group"><div class="list-h">备份内容</div><div class="box stack">
        <div class="field"><label>文件和目录<span class="grow"></span><button type="button" class="btn sm" id="f-full">${icon('server', 14)}一键整机快照</button><button type="button" class="btn sm" id="f-br">${icon('folder', 14)}浏览服务器</button></label><div class="chips" id="paths"></div><div class="sugg" id="pp"></div></div>
        <div class="field"><label>排除</label><div class="chips" id="excl"></div><div class="sugg" id="ep"></div><div class="help">tar 通配符，匹配文件或目录名。</div></div>
        <div class="field"><label>数据库</label>${seg('db', [['', '不备份'], ['mysql', 'MySQL'], ['postgres', 'PostgreSQL'], ['custom', '自定义命令']], s.db_type)}<div id="dbf"></div></div>
      </div></div>
      <div class="group"><div class="list-h">计划</div><div class="box stack" style="gap:12px">${seg('sched', [['daily', '每天'], ['hourly', '每隔几小时'], ['weekly', '每周'], ['manual', '仅手动']], s.schedule.kind)}<div id="sf"></div></div></div>
      <div class="group"><div class="list-h">存储</div><div class="box stack">
        <div class="field"><label>云盘存放目录</label><input class="inp mono" id="f-folder" value="${esc(s.folder || '')}" placeholder="${esc((settings.backup_folder ? settings.backup_folder + '/' : '') + '服务器名/任务名（留空自动生成）')}"><div class="help">相对于云盘根目录 <code>${esc(settings.root_folder || 'GBackup')}</code>，例如 <code>VPS/Daisiki-年/opt</code></div></div>
        <div class="f2"><div class="field"><label>保留最近</label><div class="row"><div class="stepper"><button type="button" data-step="-1">−</button><input id="f-keep" value="${s.keep_last}" inputmode="numeric"><button type="button" data-step="1">+</button></div><span class="small muted">份快照</span></div></div>
          <div class="field"><label>压缩</label>${seg('comp', [['zstd', 'zstd'], ['gzip', 'gzip'], ['none', '不压缩']], s.compression)}</div></div>
        <div class="opt"><div><div class="t">低资源占用模式</div><div class="d">单核低优先级压缩 + 空闲磁盘 I/O + 低内存缓冲，速度稍慢但不影响线上业务</div></div><label class="switch"><input type="checkbox" id="f-low" ${s.low_resource ? 'checked' : ''}><span></span></label></div>
        <div class="opt"><div><div class="t">AES-256 加密</div><div class="d">${settings.has_enc_password ? '上传前在服务器本地加密，Google 无法读取内容' : '先在「设置 → 加密」里设置密码'}</div></div><label class="switch"><input type="checkbox" id="f-enc" ${s.encrypt ? 'checked' : ''} ${settings.has_enc_password ? '' : 'disabled'}><span></span></label></div>
        <div class="opt"><div><div class="t">按计划自动运行</div><div class="d">关闭后只在手动点击时运行</div></div><label class="switch"><input type="checkbox" id="f-en" ${s.enabled ? 'checked' : ''}><span></span></label></div>
      </div></div>
      <div class="group"><details class="more" ${s.pre_cmd || s.post_cmd || s.bwlimit ? 'open' : ''}><summary>${icon('right', 14, '', 2.2)}高级选项</summary>
        <div class="box stack">
          <div class="field"><label>上传限速</label><input class="inp mono" id="f-bw" value="${esc(s.bwlimit)}" placeholder="留空不限，10M = 10 MB/s"></div>
          <div class="field"><label>备份前执行</label><textarea class="ta" id="f-pre" placeholder="docker exec redis redis-cli SAVE">${esc(s.pre_cmd)}</textarea></div>
          <div class="field"><label>备份后执行</label><textarea class="ta" id="f-post" placeholder="curl -fsS https://hc-ping.com/your-uuid">${esc(s.post_cmd)}</textarea></div>
        </div></details></div>`,
    foot: `<button class="btn gray" data-close>取消</button><button class="btn" id="f-save">保存</button><button class="btn pri" id="f-run">保存并备份</button>`,
  });
  const E = (q) => $(q, d.el);
  const chips = (box, key, ph) => {
    const render = () => {
      E(box).innerHTML = s[key].map((p, i) => `<span class="chip">${esc(p)}<button type="button" data-rm="${i}" aria-label="移除">${icon('x', 10, '', 3)}</button></span>`).join('') + `<input placeholder="${s[key].length ? '' : ph}">`;
      $$('[data-rm]', E(box)).forEach(b => b.onclick = (ev) => { ev.stopPropagation(); s[key].splice(+b.dataset.rm, 1); render(); sugg(); });
      const inp = $('input', E(box));
      const add = () => { const v = inp.value.trim().replace(/,$/, ''); if (v && !s[key].includes(v)) { s[key].push(v); render(); sugg(); $('input', E(box)).focus(); } else inp.value = ''; };
      inp.onkeydown = (e) => {
        if (e.key === 'Enter' || e.key === ',' || e.key === ' ') { e.preventDefault(); add(); }
        else if (e.key === 'Backspace' && !inp.value && s[key].length) { s[key].pop(); render(); sugg(); $('input', E(box)).focus(); }
      };
      inp.onblur = () => inp.value.trim() && add();
      inp.onpaste = (e) => { const t = e.clipboardData.getData('text'); if (/[\s,]/.test(t.trim())) { e.preventDefault(); t.split(/[\s,]+/).filter(Boolean).forEach(v => !s[key].includes(v) && s[key].push(v)); render(); sugg(); } };
    };
    E(box).onclick = (e) => { if (e.target === E(box)) $('input', E(box)).focus(); };
    render();
  };
  const sugg = () => {
    E('#pp').innerHTML = PATH_PRESETS.map(p => `<button type="button" class="${s.paths.includes(p) ? 'used' : ''}" data-p="${p}">+ ${p}</button>`).join('');
    E('#ep').innerHTML = EXCL_PRESETS.map(p => `<button type="button" class="${s.excludes.includes(p) ? 'used' : ''}" data-e="${p}">+ ${p}</button>`).join('');
    $$('[data-p]', E('#pp')).forEach(b => b.onclick = () => { if (!s.paths.includes(b.dataset.p)) s.paths.push(b.dataset.p); chips('#paths', 'paths', '输入路径后回车'); sugg(); });
    $$('[data-e]', E('#ep')).forEach(b => b.onclick = () => { if (!s.excludes.includes(b.dataset.e)) s.excludes.push(b.dataset.e); chips('#excl', 'excludes', '如 *.log'); sugg(); });
  };
  chips('#paths', 'paths', '输入路径后回车，例如 /var/www'); chips('#excl', 'excludes', '如 *.log'); sugg();
  const readDB = () => { const n = E('#f-dbn'), a = E('#f-dba'); if (n) s.db_names = n.value; if (a) s.db_args = a.value; };
  const renderDB = () => {
    const f = E('#dbf');
    if (!s.db_type) { f.innerHTML = ''; return; }
    if (s.db_type === 'custom') { f.innerHTML = `<textarea class="ta" id="f-dba" style="margin-top:4px" placeholder="标准输出会保存为 _databases/custom-dump.sql&#10;docker exec mysql sh -c 'mysqldump -uroot -p&quot;$MYSQL_ROOT_PASSWORD&quot; --all-databases'">${esc(s.db_args)}</textarea><div class="help">适合 Docker 里的数据库：用 docker exec 导出到标准输出即可。</div>`; return; }
    const my = s.db_type === 'mysql';
    f.innerHTML = `<div class="f2" style="margin-top:4px"><input class="inp mono" id="f-dbn" value="${esc(s.db_names)}" placeholder="库名，空格分隔；留空 = 全部"><input class="inp mono" id="f-dba" value="${esc(s.db_args)}" placeholder="连接参数（可选）${my ? ' -uroot -h127.0.0.1' : ' -U postgres'}"></div><div class="help">${my ? '推荐把账号密码写在服务器的 /root/.my.cnf，这里留空；使用 --single-transaction 热备，不锁表。' : '留空时以系统用户 postgres 执行 pg_dump；单库用 -Fc 格式导出。'}</div>`;
  };
  renderDB();
  const readSched = () => { const e = E('#f-ev'), t = E('#f-tm'); if (e) s.schedule.every = +e.value || 6; if (t) s.schedule.time = t.value || '03:30'; };
  const renderSched = () => {
    const c = s.schedule, f = E('#sf');
    const tm = `<input type="time" class="inp" id="f-tm" value="${esc(c.time)}" style="width:120px">`;
    if (c.kind === 'manual') f.innerHTML = `<div class="small muted">只在点击「立即备份」时运行。</div>`;
    else if (c.kind === 'daily') f.innerHTML = `<div class="row wrap"><span class="muted">每天</span>${tm}</div>`;
    else if (c.kind === 'hourly') f.innerHTML = `<div class="row wrap"><span class="muted">每</span><select class="sel" id="f-ev" style="width:80px">${[1, 2, 3, 4, 6, 8, 12].map(n => `<option ${n === c.every ? 'selected' : ''}>${n}</option>`).join('')}</select><span class="muted">小时，分钟取</span>${tm}</div><div class="help" style="margin-top:6px">从 0 点对齐，例如每 6 小时 03:30 会在 00:30、06:30、12:30、18:30 运行。</div>`;
    else f.innerHTML = `<div class="row wrap"><div class="seg sm">${WD.map((x, i) => `<button type="button" data-wd="${i}" class="${c.weekday === i ? 'on' : ''}">周${x}</button>`).join('')}</div>${tm}</div>`;
    $$('[data-wd]', f).forEach(b => b.onclick = () => { readSched(); c.weekday = +b.dataset.wd; renderSched(); });
  };
  renderSched();
  d.el.addEventListener('click', (e) => {
    const b = e.target.closest('[data-seg]'); if (!b) return;
    const v = b.dataset.v;
    $$('button', b.parentElement).forEach(x => x.classList.toggle('on', x === b));
    if (b.dataset.seg === 'db') { readDB(); if (s.db_type !== v) s.db_args = ''; s.db_type = v; renderDB(); }
    if (b.dataset.seg === 'sched') { readSched(); s.schedule.kind = v; renderSched(); }
    if (b.dataset.seg === 'comp') s.compression = v;
  });
  $$('[data-step]', d.el).forEach(b => b.onclick = () => { const i = E('#f-keep'); i.value = Math.max(1, Math.min(999, (+i.value || 0) + +b.dataset.step)); });
  E('#f-full').onclick = () => {
    if (!E('#f-name').value.trim()) E('#f-name').value = '整机快照';
    s.paths = ['/'];
    s.excludes = ['/proc', '/sys', '/dev', '/run', '/tmp', '/mnt', '/media', '/var/cache', '/var/tmp', '/lost+found', '/swapfile', '/swap.img', '*.log', '*.tmp', '.cache'];
    s.compression = 'zstd';
    s.low_resource = true;
    E('#f-low').checked = true;
    if (+E('#f-keep').value > 3) E('#f-keep').value = 3;
    $$('[data-seg="comp"]', d.el).forEach(x => x.classList.toggle('on', x.dataset.v === 'zstd'));
    chips('#paths', 'paths', '输入路径后回车');
    chips('#excl', 'excludes', '输入规则后回车');
    sugg();
    toast('已套用整机快照配置，并自动开启低资源模式');
  };
  E('#f-br').onclick = () => fileBrowser(E('#f-agent').value, s.paths[s.paths.length - 1] || '/', (picked) => { picked.forEach(p => !s.paths.includes(p) && s.paths.push(p)); chips('#paths', 'paths', '输入路径后回车'); sugg(); });
  const save = async (btn, run) => {
    const pi = $('#paths input', d.el).value.trim(); if (pi && !s.paths.includes(pi)) s.paths.push(pi);
    const ei = $('#excl input', d.el).value.trim(); if (ei && !s.excludes.includes(ei)) s.excludes.push(ei);
    readDB(); readSched();
    const body = { ...s, name: E('#f-name').value.trim(), agent_id: E('#f-agent').value, folder: E('#f-folder').value.trim(), keep_last: +E('#f-keep').value || 7, low_resource: E('#f-low').checked, encrypt: E('#f-enc').checked, enabled: E('#f-en').checked, bwlimit: E('#f-bw').value.trim(), pre_cmd: E('#f-pre').value, post_cmd: E('#f-post').value };
    if (!body.name) { const i = E('#f-name'); i.focus(); i.classList.remove('shake'); void i.offsetWidth; i.classList.add('shake'); return toast('请填写任务名称', 'error'); }
    try {
      const saved = await busy(btn, () => id ? api('PUT', '/api/jobs/' + id, body) : api('POST', '/api/jobs', body));
      d.close(); toast(id ? '已保存' : '任务已创建');
      if (here() === '/jobs/' + saved.id) router(); else go('#/jobs/' + saved.id);
      if (run) { const r = await api('POST', `/api/jobs/${saved.id}/run`); setTimeout(() => GB.showRun(r.id), 200); }
    } catch (e) { toast(e.message, 'error'); }
  };
  E('#f-save').onclick = (e) => save(e.currentTarget, false);
  E('#f-run').onclick = (e) => save(e.currentTarget, true);
};

// ================= remote file picker =================
function fileBrowser(agentId, start, onPick) {
  let cur = start.startsWith('/') ? start : '/';
  const sel = new Set();
  const d = sheet({
    title: '选择要备份的文件', size: 'lg', flush: true, sub: '点击文件夹进入，点圆圈选择',
    body: `<div style="display:flex;flex-direction:column;height:min(480px,60vh)"><div class="fb-bar"><button class="iconbtn" id="fb-up" title="上一级">${icon('left', 17, '', 2.2)}</button><div class="fb-path" id="fb-p"></div><div class="search" style="width:180px">${icon('right', 13)}<input class="inp" id="fb-go" placeholder="前往路径…"></div></div><div class="fb-list" id="fb-l"></div></div>`,
    foot: `<div class="l small muted" id="fb-c">未选择</div><button class="btn" id="fb-this">选择当前文件夹</button><button class="btn pri" id="fb-add" disabled>添加</button>`,
  });
  const E = (q) => $(q, d.el);
  const join = (a, b) => (a.endsWith('/') ? a : a + '/') + b;
  const count = () => { E('#fb-c').textContent = sel.size ? `已选 ${sel.size} 项` : '未选择'; E('#fb-add').disabled = !sel.size; E('#fb-add').textContent = sel.size ? `添加 ${sel.size} 项` : '添加'; };
  const load = async (p) => {
    E('#fb-l').innerHTML = `<div style="display:grid;place-items:center;height:100%"><span class="spin"></span></div>`;
    try {
      const r = await GET(`/api/agents/${agentId}/fs?path=${encodeURIComponent(p)}`);
      cur = r.path || p;
      const parts = cur.split('/').filter(Boolean);
      E('#fb-p').innerHTML = `<button data-p="/">/</button>` + parts.map((x, i) => `<button data-p="/${parts.slice(0, i + 1).join('/')}">${esc(x)}</button><span class="sp">/</span>`).join('');
      $$('#fb-p button', d.el).forEach(b => b.onclick = () => load(b.dataset.p));
      E('#fb-l').innerHTML = r.entries.length ? r.entries.map(e => {
        const full = join(cur, e.name);
        return `<div class="fb-row ${sel.has(full) ? 'picked' : ''}" data-f="${esc(full)}" data-d="${e.dir ? 1 : ''}"><span class="cb ${sel.has(full) ? 'on' : ''}" data-cb>${icon('check', 12, '', 3)}</span><span style="width:26px;display:grid;place-items:center">${e.dir ? FOLDER(24) : icon('file', 18, 'faint')}</span><span class="nm">${esc(e.name)}</span><span class="sz">${e.dir ? '' : bytes(e.size)}</span>${e.dir ? icon('right', 14, 'faint', 2.2) : ''}</div>`;
      }).join('') : `<div class="empty mini"><p>空文件夹</p></div>`;
      $$('.fb-row', d.el).forEach(row => row.onclick = (ev) => {
        const f = row.dataset.f;
        if (ev.target.closest('[data-cb]') || !row.dataset.d) { sel.has(f) ? sel.delete(f) : sel.add(f); row.classList.toggle('picked', sel.has(f)); $('.cb', row).classList.toggle('on', sel.has(f)); count(); }
        else load(f);
      });
    } catch (e) { E('#fb-l').innerHTML = `<div style="padding:16px"><div class="note err">${ficon('alert', 16)}<div>${esc(e.message)}</div></div></div>`; }
  };
  E('#fb-up').onclick = () => { if (cur !== '/') load(cur.replace(/\/[^/]+\/?$/, '') || '/'); };
  E('#fb-go').onkeydown = (e) => { if (e.key === 'Enter' && e.target.value.trim()) { load(e.target.value.trim()); e.target.value = ''; } };
  E('#fb-this').onclick = () => { onPick([cur]); d.close(); };
  E('#fb-add').onclick = () => { onPick([...sel]); d.close(); };
  load(cur);
}

// ================= runs =================
async function pageRuns(el) {
  let f = '', lastSig = '';
  const draw = (runs, silent = false) => {
    const sig = f + '\0' + JSON.stringify(runs);
    if (silent && sig === lastSig) return;
    lastSig = sig;
    el.innerHTML = `<div class="page${silent ? ' no-anim' : ''}">
      <div class="ph"><div><h1>运行记录</h1><div class="sub">备份与还原的执行历史</div></div>
        <div class="acts"><div class="seg" id="rf">${[['', '全部'], ['running', '运行中'], ['success', '成功'], ['failed', '失败']].map(([v, l]) => `<button data-v="${v}" class="${f === v ? 'on' : ''}">${l}</button>`).join('')}</div></div></div>
      ${runs.length ? `<div class="list">${runs.map(runRow).join('')}</div>` : `<div class="card empty mini"><p>没有记录</p></div>`}
    </div>`;
    $$('#rf button').forEach(b => b.onclick = async () => { f = b.dataset.v; draw(await GET('/api/runs?status=' + f)); });
  };
  draw(await GET('/api/runs'));
  setRefresh(async () => { try { const r = await GET('/api/runs?status=' + f); if (here() === '/runs' && !layers.length) draw(r, true); } catch (e) {} }, 5000, el);
}
function colorLog(text) {
  return esc(text).split('\n').map(l => {
    const m = l.match(/^(\d\d:\d\d:\d\d)\s\s(.*)$/);
    let ts = '', b = l;
    if (m) { ts = `<span class="ts">${m[1]}</span>  `; b = m[2]; }
    let c = '';
    if (/^✔/.test(b)) c = 'ok';
    else if (/^✖|error|failed|失败/i.test(b)) c = 'err';
    else if (/^⚠|warn/i.test(b)) c = 'warn';
    else if (/^\[(tar|zstd|gzip|pigz|rclone|openssl|pre|post|mysqldump|pg_dump|dump)\]/.test(b)) c = 'dim';
    else if (/^(…|🗑|💡)/.test(b)) c = 'hl';
    return ts + (c ? `<span class="${c}">${b}</span>` : b);
  }).join('\n');
}
GB.showRun = async (runId) => {
  let timer, follow = true, lastLen = -1, wasActive = false, logText = '';
  const d = sheet({
    title: '运行详情', sub: '加载中…', size: 'xl', flush: true,
    body: `<div id="rh"></div><div class="term" id="term"></div>`,
    foot: `<div class="l small muted" id="ri"></div><button class="btn" id="cl">${icon('copy', 14)}复制日志</button><button class="btn pri" data-close>完成</button>`,
    onClose: () => clearTimeout(timer),
  });
  const E = (q) => $(q, d.el);
  E('#term').addEventListener('scroll', (e) => { const t = e.target; follow = t.scrollHeight - t.scrollTop - t.clientHeight < 40; });
  E('#cl').onclick = () => copyText(logText);
  const tick = async () => {
    try {
      const { run: r, log } = await GET('/api/runs/' + runId);
      logText = log;
      const active = r.status === 'running' || r.status === 'queued';
      $('.s-head h3', d.el).textContent = `${r.type === 'restore' ? '还原' : '备份'} · ${r.job_name || '已删除的任务'}`;
      $('.s-head .sub', d.el).textContent = `${r.agent_name || ''} · ${r.trigger === 'manual' ? '手动' : '定时'} · ${fmt(r.created, true)}`;
      E('#rh').innerHTML = `<div class="run-meta">
          <div><div class="k">状态</div><div class="v">${st(r.status)}</div></div>
          <div><div class="k">阶段</div><div class="v">${r.status === 'queued' ? '等待领取' : PHASE[r.phase] || '—'}</div></div>
          <div><div class="k">已传输</div><div class="v">${bytes(r.size || r.bytes)}</div></div>
          <div><div class="k">耗时</div><div class="v">${r.status === 'queued' ? '—' : dur(r.started, r.finished)}</div></div></div>
        ${active ? '<div class="progress"><i></i></div>' : ''}
        ${r.snapshot || r.target ? `<div class="small muted" style="padding:0 24px 12px">${r.snapshot ? `快照 <span class="mono" style="color:var(--label)">${esc(r.snapshot)}</span>` : ''}${r.target ? ` → <span class="mono" style="color:var(--label)">${esc(r.target)}</span>` : ''}</div>` : ''}
        ${r.status === 'failed' && r.error ? `<div style="padding:0 24px 14px"><div class="note err">${ficon('alert', 16)}<div class="grow">${esc(r.error)}</div><button class="btn sm" id="ask-ai">${icon('sparkle', 13)}让助手分析</button></div></div>` : ''}
        ${r.status === 'queued' ? `<div style="padding:0 24px 14px"><div class="note warn">${ficon('clock', 16)}<div>已排队。服务器在线的话几秒内开始；离线则在它重新上线后执行。</div></div></div>` : ''}`;
      const ask = E('#ask-ai');
      if (ask) ask.onclick = () => { d.close(); GB.askAI(`运行记录 ${r.id}（任务「${r.job_name}」）失败了，帮我看看日志，分析原因并给出修复办法。`); };
      if (log.length !== lastLen) {
        lastLen = log.length;
        E('#term').innerHTML = (log ? colorLog(log.trimEnd()) : '<span class="dim">等待日志…</span>') + (active ? '\n<span class="cur"></span>' : '');
        if (follow) E('#term').scrollTop = E('#term').scrollHeight;
      }
      E('#ri').textContent = active ? '实时刷新中' : '';
      if (wasActive && !active) { toast(r.status === 'success' ? (r.type === 'restore' ? '还原完成' : '备份完成') : '运行失败', r.status === 'success' ? 'success' : 'error'); S.storage = null; }
      wasActive = active;
      if (active && d.el.isConnected) timer = setTimeout(tick, 1500);
    } catch (e) { E('#term').textContent = e.message; }
  };
  tick();
};

// ================= file sharing =================
GB.shareFile = (filePath, fileName, fileSize = 0) => {
  let expire = 168;
  const d = sheet({
    title: '分享文件', sub: `<span class="mono">${esc(fileName)}</span>${fileSize ? ' · ' + bytes(fileSize) : ''}`, size: 'md', gray: true,
    body: `<div id="sh-form" class="stack">
      <div class="group" style="margin-bottom:0"><div class="list-h">有效期</div><div class="box">
        <div class="seg" id="sh-exp"><button type="button" data-h="24">24 小时</button><button type="button" data-h="168" class="on">7 天</button><button type="button" data-h="720">30 天</button><button type="button" data-h="0">永久有效</button></div>
      </div></div>
      <div class="group" style="margin-bottom:0"><div class="list-h">访问保护（可选）</div><div class="box">
        <div class="igrp"><input class="inp mono" id="sh-code" placeholder="留空表示公开直链，无需提取码" maxlength="32" autocomplete="off"><button type="button" class="btn" id="sh-rand">随机提取码</button></div>
        <div class="help" style="margin-top:8px">获得链接的人可以直接打开网页查看并下载该文件；随时可在「设置 → 外链分享」中取消。</div>
      </div></div>
    </div><div id="sh-done" style="display:none" class="stack"></div>`,
    foot: `<button class="btn gray" data-close>取消</button><button class="btn pri" id="sh-go">${icon('share', 15)}创建分享链接</button>`,
  });
  const E = (q) => $(q, d.el);
  $$('#sh-exp button', d.el).forEach(b => b.onclick = () => { expire = +b.dataset.h; $$('#sh-exp button', d.el).forEach(x => x.classList.toggle('on', x === b)); });
  E('#sh-rand').onclick = () => { const chars = '23456789abcdefghjkmnpqrstuvwxyz'; let c = ''; for (let i = 0; i < 4; i++) c += chars[Math.floor(Math.random() * chars.length)]; E('#sh-code').value = c; };
  E('#sh-go').onclick = async (e) => {
    try {
      const sh = await busy(e.currentTarget, () => api('POST', '/api/shares', { path: filePath, size: fileSize, expire_hours: expire, code: E('#sh-code').value.trim() }));
      E('#sh-form').style.display = 'none';
      const done = E('#sh-done');
      done.style.display = '';
      done.innerHTML = `<div class="note ok">${ficon('check', 16)}<div><b>分享链接已创建</b>${sh.code ? ` · 已自动附带提取码 <code style="font-weight:700">${esc(sh.code)}</code>，打开即可直接下载` : ' · 公开直链'}</div></div>
        <div class="code" style="padding-right:52px">${esc(sh.url)}<button class="iconbtn cp" id="sh-cp" title="复制">${icon('copy', 15)}</button></div>
        <div class="row" style="justify-content:flex-end"><a class="btn" href="${esc(sh.url)}" target="_blank" rel="noopener">${icon('link', 14)}打开预览</a><button class="btn pri" id="sh-cpall">${icon('copy', 14)}复制直链</button></div>`;
      $('.s-foot', d.el).innerHTML = `<button class="btn pri" data-close>完成</button>`;
      E('#sh-cp').onclick = () => copyText(sh.url);
      E('#sh-cpall').onclick = () => copyText(sh.url);
      copyText(sh.url);
    } catch (err) { toast(err.message, 'error'); }
  };
};

// ================= settings =================
async function pageSettings(el) {
  const [s, shares] = await Promise.all([GET('/api/settings'), GET('/api/shares').catch(() => [])]);
  const driveOK = !!(S.overview && S.overview.drive_configured);
  const mode = s.impersonate && !s.shared_drive_id ? 'imp' : 'shared';
  const aiP = s.ai_provider || 'openai';
  const groups = [
    { title: '存储与服务', items: [
      ['drive', 'Google Drive', 'cloud', 'blue', driveOK],
      ['shares', '外链分享', 'share', 'purple', shares.some(x => !x.expired)],
      ['ai', 'AI 助手', 'sparkle', 'indigo', s.ai_ready],
    ] },
    { title: '安全与系统', items: [
      ['enc', '数据加密', 'lock', 'gray', s.has_enc_password],
      ['notify', '告警通知', 'bell', 'red', !!(s.tg_token || s.webhook)],
      ['ha', '高可用', 'server', 'blue', !!s.cluster],
      ['panel', '面板地址', 'globe', 'green', !!s.public_url],
      ['update', '软件更新', 'refresh', 'indigo', false],
      ['security', '管理员密码', 'key', 'orange', false],
    ] },
  ];
  const initTab = S.jumpTo || S.setTab || 'drive';
  S.jumpTo = null;
  el.innerHTML = `<div class="page">
    <div class="ph"><div><h1>设置</h1></div></div>
    <div class="set-layout">
      <div class="set-nav">${groups.map(g => `<div class="set-grp"><div class="set-grp-t">${g.title}</div><div class="list">${g.items.map(([k, l, ic, c, ok]) => `<div class="li ${k === initTab ? 'on' : ''}" data-s="${k}"><span class="sq-ic tile-ic ${c}">${ficon(ic, 15)}</span><span class="grow" style="font-size:var(--fs-base);font-weight:500">${l}</span>${ok ? '<span class="sdot" title="已配置"></span>' : ''}</div>`).join('')}</div></div>`).join('')}</div>
      <div>
        ${s.dev_remote ? `<div class="note warn" style="margin-bottom:20px">${icon('alert', 16)}<div>开发模式：备份写入本地目录 <code>${esc(s.dev_remote)}</code>（GB_DEV_REMOTE），Google Drive 设置不生效。</div></div>` : ''}
        <section class="set-sec" id="s-drive">
          <h2>Google Drive ${driveOK ? '<span class="pill green">已连接</span>' : '<span class="pill orange">未完成</span>'}</h2>
          <div class="card pad stack">
            <details class="more" ${s.sa_email ? '' : 'open'}><summary>${icon('right', 14, '', 2.2)}如何获取服务账号（约 5 分钟）</summary>
              <ol class="steps">
                <li><div>打开 <b>Google Cloud Console</b>，新建或选择一个项目，在「API 和服务 → 库」里启用 <b>Google Drive API</b>。</div></li>
                <li><div>「IAM 和管理 → 服务账号」→ <b>创建服务账号</b>，名字随意，不需要授予角色。</div></li>
                <li><div>进入该服务账号 →「密钥」→「添加密钥 → 创建新密钥」→ 选 <b>JSON</b>，把下载的文件拖到下面。</div></li>
                <li><div>在 Google Drive 新建一个<b>共享云端硬盘</b>，在「管理成员」里把服务账号邮箱加为<b>内容管理员</b>。</div></li>
                <li><div>回到这里点「检测」选中这个共享云端硬盘，保存后点「测试连接」。</div></li>
              </ol></details>
            <div class="field"><label>服务账号密钥</label><div id="sa">${s.sa_email ? saCard(s.sa_email, '项目 ' + s.sa_project, true) : saDrop()}</div></div>
            <div class="field"><label>存储位置</label><div class="seg" id="dm"><button data-v="shared" class="${mode === 'shared' ? 'on' : ''}">共享云端硬盘</button><button data-v="imp" class="${mode === 'imp' ? 'on' : ''}">模拟用户</button></div></div>
            <div class="field" id="m-shared" style="${mode === 'shared' ? '' : 'display:none'}"><label>共享云端硬盘 ID</label>
              <div class="igrp"><input class="inp mono" id="sd" value="${esc(s.shared_drive_id)}" placeholder="0AbCdEf…Uk9PVA"><button class="btn" id="sd-d">${icon('search', 14)}检测</button></div>
              <input type="hidden" id="sdn" value="${esc(s.shared_drive_name)}"><div id="sd-l"></div>
              <div class="help" id="sd-h">${s.shared_drive_name ? `当前：<b>${esc(s.shared_drive_name)}</b>` : '在浏览器打开共享云端硬盘时，地址栏 folders/ 后面的那一串'}</div></div>
            <div class="field" id="m-imp" style="${mode === 'imp' ? '' : 'display:none'}"><label>模拟的用户邮箱</label><input class="inp" id="imp" value="${esc(s.impersonate)}" placeholder="backup@yourcompany.com">
              <div class="help">需要超级管理员在 Admin 控制台「安全 → API 控制 → 全网域委派」中，为服务账号的 Client ID 授权 <code>https://www.googleapis.com/auth/drive</code>。</div></div>
            <div class="f2" style="max-width:560px">
              <div class="field"><label>根目录</label><input class="inp" id="root" value="${esc(s.root_folder)}" placeholder="GBackup"></div>
              <div class="field"><label>服务器备份目录</label><input class="inp" id="bfold" value="${esc(s.backup_folder ?? 'VPS')}" placeholder="VPS"></div>
            </div>
            <div id="dt"></div>
            <div class="row"><button class="btn pri" id="d-save">保存</button><button class="btn" id="d-test">测试连接</button></div>
          </div>
        </section>
        <section class="set-sec" id="s-ai">
          <h2>AI 助手 ${s.ai_ready ? '<span class="pill green">已配置</span>' : ''}</h2>
          <div class="card pad stack">
            <div class="field"><label>接口类型</label><div class="seg" id="aip"><button data-v="openai">OpenAI</button><button data-v="anthropic">Anthropic Claude</button><button data-v="openai_compat">OpenAI 兼容</button></div><div class="help" id="aip-h"></div></div>
            <div class="f2">
              <div class="field"><label>API Key</label><input class="inp mono" id="aik" value="${esc(s.ai_key)}" placeholder="sk-…" autocomplete="off"></div>
              <div class="field"><label>模型</label><div class="combo" id="aim-c"><input class="inp mono" id="aim" value="${esc(s.ai_model)}" autocomplete="off"><button type="button" class="combo-btn" id="aim-b" tabindex="-1" aria-label="选择模型">${icon('right', 13, '', 2.4)}</button><div class="combo-menu" id="aim-m"></div></div></div>
              <div class="field full"><label>Base URL <span class="faint" style="font-weight:400" id="aib-o"></span></label><input class="inp mono" id="aib" value="${esc(s.ai_base_url)}"></div>
            </div>
            <div id="at"></div>
            <div class="row"><button class="btn pri" id="a-save">保存</button><button class="btn" id="a-test">测试</button></div>
          </div>
        </section>
        <section class="set-sec" id="s-ha">
          <h2>高可用 ${s.cluster ? '<span class="pill green">已启用</span>' : ''}</h2>
          <div class="card pad stack" id="ha"><span class="spin"></span></div>
        </section>
        <section class="set-sec" id="s-update">
          <h2>软件更新</h2>
          <div class="card pad stack" id="upd"><span class="spin"></span></div>
        </section>
        <section class="set-sec" id="s-enc">
          <h2>数据加密 ${s.has_enc_password ? '<span class="pill green">已开启</span>' : ''}</h2>
          <div class="card pad stack">
            <div class="note warn">${ficon('alert', 16)}<div><b>请务必另外保存这个密码。</b>面板丢失后也能手动解密：<br><code>openssl enc -d -aes-256-cbc -pbkdf2 -iter 100000 -in 文件.enc | zstd -d | tar -x</code></div></div>
            <div class="f2" style="max-width:560px">
              ${s.has_enc_password ? `<div class="field full"><label>当前密码</label><input class="inp" type="password" id="e0" autocomplete="off"></div>` : ''}
              <div class="field"><label>${s.has_enc_password ? '新密码' : '密码'}</label><input class="inp" type="password" id="e1" placeholder="至少 8 位" autocomplete="new-password"></div>
              <div class="field"><label>确认</label><input class="inp" type="password" id="e2" autocomplete="new-password"></div>
            </div>
            ${s.has_enc_password ? `<div class="help">更改后新备份使用新密码，旧快照仍需要旧密码才能还原。</div>` : ''}
            <div><button class="btn pri" id="e-save">${s.has_enc_password ? '更改密码' : '设置密码'}</button></div>
          </div>
        </section>
        <section class="set-sec" id="s-notify">
          <h2>告警通知</h2>
          <div class="card pad stack">
            <div class="f2">
              <div class="field"><label>Telegram Bot Token</label><input class="inp mono" id="tg-t" value="${esc(s.tg_token)}" placeholder="123456:ABC-DEF…"></div>
              <div class="field"><label>Telegram Chat ID</label><input class="inp mono" id="tg-c" value="${esc(s.tg_chat)}"></div>
              <div class="field full"><label>Webhook URL</label><input class="inp mono" id="wh" value="${esc(s.webhook)}" placeholder="Slack / Discord / 飞书 / 企业微信 …"></div>
            </div>
            <div class="opt"><div><div class="t">成功时也通知</div><div class="d">每次备份成功都发一条消息</div></div><label class="switch"><input type="checkbox" id="n-ok" ${s.notify_success ? 'checked' : ''}><span></span></label></div>
            <div class="opt"><div><div class="t">服务器离线提醒</div><div class="d">失联超过 5 分钟提醒，恢复时再通知</div></div><label class="switch"><input type="checkbox" id="n-off" ${s.notify_offline ? 'checked' : ''}><span></span></label></div>
            <div class="row"><button class="btn pri" id="n-save">保存</button><button class="btn" id="n-test">发送测试</button></div>
          </div>
        </section>
        <section class="set-sec" id="s-panel">
          <h2>面板地址</h2>
          <p class="lead">用于生成 Agent 安装命令，其他服务器必须能访问到。留空则使用 ${esc(location.origin)}。</p>
          <div class="card pad stack">
            <div class="igrp" style="max-width:520px"><input class="inp mono" id="pub" value="${esc(s.public_url)}" placeholder="${esc(location.origin)}"><button class="btn pri" id="p-save">保存</button></div>
            ${location.protocol === 'http:' && !/^(localhost|127\.)/.test(location.hostname) ? `<div class="note warn">${ficon('alert', 16)}<div>当前是 HTTP 访问，密码和令牌会明文传输。建议按 README 用 Caddy 开启 HTTPS。</div></div>` : ''}
          </div>
        </section>
        <section class="set-sec" id="s-shares">
          <h2>外链分享 ${shares.length ? `<span class="pill blue">${shares.length} 条</span>` : ''}</h2>
          <div id="shares-box"></div>
        </section>
        <section class="set-sec" id="s-security">
          <h2>管理员密码</h2>
          <div class="card pad stack">
            <div class="f2" style="max-width:560px">
              <div class="field full"><label>当前密码</label><input class="inp" type="password" id="pw0" autocomplete="current-password"></div>
              <div class="field"><label>新密码</label><input class="inp" type="password" id="pw1" placeholder="至少 8 位" autocomplete="new-password"></div>
              <div class="field"><label>确认</label><input class="inp" type="password" id="pw2" autocomplete="new-password"></div>
            </div>
            <div><button class="btn pri" id="pw-save">修改密码</button></div>
          </div>
        </section>
      </div>
    </div></div>`;
  const navItems = $$('.set-nav .li');
  const setTab = (k) => {
    S.setTab = k;
    navItems.forEach(a => a.classList.toggle('on', a.dataset.s === k));
    $$('.set-sec').forEach(sec => sec.classList.toggle('on', sec.id === 's-' + k));
    const row = $('.set-nav'), on = $('.set-nav .li.on'); // on phones the tabs scroll sideways
    if (on && row.scrollWidth > row.clientWidth) row.scrollTo({ left: on.offsetLeft - (row.clientWidth - on.offsetWidth) / 2, behavior: 'smooth' });
  };
  navItems.forEach(a => a.onclick = () => setTab(a.dataset.s));
  setTab(initTab);

  let shareList = shares;
  const renderShares = () => {
    const box = $('#shares-box'); if (!box) return;
    if (!shareList.length) {
      box.innerHTML = `<div class="card empty"><div class="art">${ficon('share', 26)}</div><h4>还没有分享链接</h4><p>前往「云盘」点击任意文件，即可创建外链分享给他人下载。</p><a class="btn pri" href="#/drive">前往云盘</a></div>`;
      return;
    }
    box.innerHTML = `<div class="list">${shareList.map(sh => `<div class="li">
      <div class="lead-ic">${DOC(sh.name, 26)}</div>
      <div class="grow">
        <div class="t ell">${esc(sh.name)}</div>
        <div class="s ell">${bytes(sh.size)} · 下载 ${sh.downloads} 次 · ${sh.code ? '提取码 <code class="mono">' + esc(sh.code) + '</code> · ' : ''}${sh.expired ? '<span style="color:var(--red)">已过期</span>' : valid(sh.expires_at) ? '有效期至 ' + fmt(sh.expires_at) : '长期有效'}</div>
      </div>
      <div class="end">
        <button class="btn sm" data-shcp="${esc(sh.id)}">${icon('copy', 13)}复制</button>
        <a class="iconbtn sm" title="打开分享页" href="${esc(sh.url)}" target="_blank" rel="noopener">${icon('link', 15)}</a>
        <button class="iconbtn sm" title="取消分享" data-shdel="${esc(sh.id)}">${icon('trash', 15)}</button>
      </div></div>`).join('')}</div>`;
    $$('[data-shcp]', box).forEach(b => b.onclick = () => { const sh = shareList.find(x => x.id === b.dataset.shcp); if (sh) copyText(sh.url); });
    $$('[data-shdel]', box).forEach(b => b.onclick = async () => {
      if (!await confirmDlg({ title: '取消这个分享？', body: '链接会立即失效，不影响云盘里的原文件。', ok: '取消分享', danger: true })) return;
      try { await api('DELETE', '/api/shares/' + b.dataset.shdel); shareList = shareList.filter(x => x.id !== b.dataset.shdel); toast('已取消分享'); renderShares(); } catch (e) { toast(e.message, 'error'); }
    });
  };
  renderShares();

  let saJSON = null, dmode = mode;
  const bindDrop = () => {
    const drop = $('#sa-drop'); if (!drop) return;
    const file = $('#sa-f');
    const read = (f) => { const rd = new FileReader(); rd.onload = () => { try { const j = JSON.parse(rd.result); if (j.type !== 'service_account') throw 0; saJSON = rd.result; $('#sa').innerHTML = saCard(j.client_email, '已读取，保存后生效', false); bindCard(j.client_email); } catch (e) { toast('不是有效的服务账号 JSON 文件', 'error'); } }; rd.readAsText(f); };
    drop.onclick = () => file.click();
    file.onchange = () => file.files[0] && read(file.files[0]);
    drop.ondragover = (e) => { e.preventDefault(); drop.classList.add('over'); };
    drop.ondragleave = () => drop.classList.remove('over');
    drop.ondrop = (e) => { e.preventDefault(); drop.classList.remove('over'); e.dataTransfer.files[0] && read(e.dataTransfer.files[0]); };
  };
  const bindCard = (email) => { const c = $('#sa-cp'); if (c) c.onclick = () => copyText(email); const ch = $('#sa-ch'); if (ch) ch.onclick = () => { $('#sa').innerHTML = saDrop(); bindDrop(); }; };
  bindDrop(); bindCard(s.sa_email);
  $$('#dm button').forEach(b => b.onclick = () => { dmode = b.dataset.v; $$('#dm button').forEach(x => x.classList.toggle('on', x === b)); $('#m-shared').style.display = dmode === 'shared' ? '' : 'none'; $('#m-imp').style.display = dmode === 'imp' ? '' : 'none'; });
  const dBody = () => { const b = { root_folder: $('#root').value, backup_folder: $('#bfold').value }; if (saJSON) b.sa_json = saJSON; if (dmode === 'shared') Object.assign(b, { shared_drive_id: $('#sd').value, shared_drive_name: $('#sdn').value, impersonate: '' }); else Object.assign(b, { impersonate: $('#imp').value, shared_drive_id: '', shared_drive_name: '' }); return b; };
  $('#sd-d').onclick = async (e) => {
    try {
      if (saJSON) { await api('PUT', '/api/settings', { sa_json: saJSON }); saJSON = null; }
      const drives = await busy(e.currentTarget, () => api('POST', '/api/settings/list-drives'));
      if (!drives || !drives.length) { $('#sd-l').innerHTML = `<div class="note warn" style="margin-top:8px">${icon('alert', 16)}<div>服务账号看不到任何共享云端硬盘，请确认已把服务账号邮箱加为成员。</div></div>`; return; }
      $('#sd-l').innerHTML = `<div class="list" style="margin-top:8px;box-shadow:0 0 0 .5px var(--sep-2)">${drives.map(x => `<div class="li go" data-id="${esc(x.id)}" data-n="${esc(x.name)}"><span style="width:32px">${FOLDER(30)}</span><div class="grow"><div class="t">${esc(x.name)}</div><div class="s mono" style="font-size:var(--fs-xs)">${esc(x.id)}</div></div>${x.id === $('#sd').value ? '<span class="pill green">当前</span>' : '<span class="btn sm">选择</span>'}</div>`).join('')}</div>`;
      $$('#sd-l [data-id]').forEach(it => it.onclick = () => { $('#sd').value = it.dataset.id; $('#sdn').value = it.dataset.n; $('#sd-h').innerHTML = `已选择 <b>${esc(it.dataset.n)}</b>，记得保存`; $('#sd-l').innerHTML = ''; });
    } catch (err) { toast(err.message, 'error'); }
  };
  $('#d-save').onclick = async (e) => { try { await busy(e.currentTarget, () => api('PUT', '/api/settings', dBody())); toast('已保存'); saJSON = null; S.storage = null; loadStorage(true); pageSettings(el); } catch (err) { toast(err.message, 'error'); } };
  $('#d-test').onclick = async (e) => {
    try {
      await api('PUT', '/api/settings', dBody()); saJSON = null;
      const r = await busy(e.currentTarget, () => api('POST', '/api/settings/test-drive'));
      const ab = r.about || {};
      $('#dt').innerHTML = `<div class="note ok">${ficon('check', 16)}<div><b>连接成功，读写正常</b>${ab.used !== undefined ? `<br>已使用 ${bytes(ab.used)}${ab.total ? '，共 ' + bytes(ab.total) : ''}` : ''}</div></div>`;
      loadStorage(true); GET('/api/overview').then(updateTop);
    } catch (err) { $('#dt').innerHTML = `<div class="note err">${ficon('alert', 16)}<div><b>连接失败</b><br><span class="mono" style="font-size:var(--fs-xs);word-break:break-all">${esc(err.message)}</span></div></div>`; }
  };

  let prov = aiP;
  const PRESET_URLS = { openai: 'https://api.openai.com/v1', anthropic: 'https://api.anthropic.com', openai_compat: '' };
  const MODELS = {
    openai: [['gpt-6.2-sol', '主力推荐'], ['gpt-6.2-astra', '旗舰'], ['gpt-6.1-terra', '均衡'], ['gpt-6-luna', '轻量快速']],
    anthropic: [['claude-opus-5-5', '主力推荐'], ['claude-sonnet-5-5', '均衡'], ['claude-haiku-5-5', '轻量快速'], ['claude-fable-5-2', '深度推理']],
    openai_compat: [['deepseek-flash', 'DeepSeek V4.1'], ['deepseek-v4-pro', 'DeepSeek 旗舰'], ['qwen4-max', '通义千问 4'], ['kimi-k3.1-pro', 'Kimi K3.1'], ['kimi-k3.1-pro-highspeed', 'Kimi 极速']],
  };
  // Models the key can really use, asked once per provider, address and key. Until then: common ones.
  const found = {};
  const aiForm = () => ({ ai_provider: prov, ai_base_url: $('#aib').value.trim(), ai_key: $('#aik').value.trim() });
  const formKey = () => JSON.stringify(aiForm());
  const detectModels = async (force) => {
    const f = aiForm(), k = formKey();
    if (!f.ai_key || (prov === 'openai_compat' && !f.ai_base_url) || (found[k] && !force)) return;
    found[k] = { busy: true };
    renderModelMenu(menuFilter);
    try { found[k] = { list: (await api('POST', '/api/settings/ai-models', f)).models.map(m => [m.id, m.name || '']) }; }
    catch (e) { found[k] = { err: e.message }; }
    if ($('#aim-m') && formKey() === k) renderModelMenu(menuFilter);
  };
  let menuFilter = '';
  const renderModelMenu = (filter = '') => {
    menuFilter = filter;
    const cur = $('#aim').value.trim();
    const q = filter.trim().toLowerCase();
    const st = found[formKey()] || {};
    const all = st.list?.length ? st.list : MODELS[prov] || [];
    const list = all.filter(([m, d]) => !q || m.toLowerCase().includes(q) || d.toLowerCase().includes(q));
    const menu = $('#aim-m');
    const head = st.busy ? '<span class="spin"></span><span>正在识别可用模型…</span>'
      : st.err ? `<span>${esc(st.err)}</span><button type="button" data-re>重试</button>`
      : st.list ? `<span>${!st.list.length ? '接口没有返回模型，以下为常用模型' : cur && !q && !all.some(([m]) => m === cur) ? `可用的有 ${all.length} 个，不包含当前填写的模型` : `已识别 ${all.length} 个可用模型`}</span><button type="button" data-re>刷新</button>`
      : '<span>常用模型，填写 API Key 后自动识别</span>';
    menu.innerHTML = `<div class="cm-h ${st.err ? 'err' : ''}">${head}</div>` + list.map(([m, d]) => `<button type="button" data-m="${esc(m)}" class="${m === cur ? 'on' : ''}"><span class="cm-n">${esc(m)}</span><span class="cm-d">${esc(d)}</span></button>`).join('');
    menu.onmousedown = (ev) => ev.preventDefault(); // keep the field focused, or the menu closes
    $$('[data-m]', menu).forEach(b => b.onclick = () => { $('#aim').value = b.dataset.m; $('#aim-c').classList.remove('open'); });
    const re = $('[data-re]', menu); if (re) re.onclick = () => detectModels(true);
  };
  const aimC = $('#aim-c'), aimI = $('#aim'), aimB = $('#aim-b');
  aimI.onfocus = () => { renderModelMenu(''); aimC.classList.add('open'); detectModels(); };
  aimI.oninput = () => { renderModelMenu(aimI.value); aimC.classList.add('open'); };
  $('#aik').onchange = $('#aib').onchange = () => detectModels();
  aimI.onblur = () => setTimeout(() => aimC.classList.remove('open'), 120);
  aimI.onkeydown = (e) => { if (e.key === 'Escape') aimC.classList.remove('open'); };
  aimB.onmousedown = (e) => { e.preventDefault(); if (aimC.classList.contains('open')) aimC.classList.remove('open'); else { renderModelMenu(''); aimC.classList.add('open'); aimI.focus(); } };

  // Key, model and address belong to a provider: switching must not carry them over to another one.
  let drafts = {}, savedProv = aiP;
  const aSave = async () => { await api('PUT', '/api/settings', aBody()); savedProv = prov; drafts = {}; };
  const setProv = (p, switched) => {
    if (switched && p === prov) return;
    if (switched) {
      drafts[prov] = ['#aik', '#aim', '#aib'].map(q => $(q).value);
      const d = drafts[p] || ['', '', PRESET_URLS[p]];
      ['#aik', '#aim', '#aib'].forEach((q, i) => $(q).value = d[i]);
    }
    prov = p; $$('#aip button').forEach(x => x.classList.toggle('on', x.dataset.v === p));
    renderModelMenu('');
    $('#aim').placeholder = p === 'openai' ? 'gpt-6.2-sol（默认）' : p === 'anthropic' ? 'claude-opus-5-5（默认）' : '例如 deepseek-flash';
    $('#aib').placeholder = p === 'openai' ? 'https://api.openai.com/v1' : p === 'anthropic' ? 'https://api.anthropic.com（默认）' : 'https://api.deepseek.com/v1';
    $('#aib-o').textContent = p === 'openai' ? '默认官方地址，使用代理时可修改' : p === 'anthropic' ? '可选，使用代理时填写' : '必填，以 /v1 结尾';
    $('#aip-h').innerHTML = p === 'openai'
      ? '使用 OpenAI 官方接口，已预设 https://api.openai.com/v1，默认模型 gpt-6.2-sol。'
      : p === 'anthropic'
        ? '使用官方 Anthropic SDK，默认模型 claude-opus-5-5；支持的模型会开启服务端拒答回退。'
        : '适用于 DeepSeek、通义千问、Kimi、OpenRouter 等支持 function calling 的 /chat/completions 接口。';
    if (p === 'openai' && !$('#aib').value.trim()) $('#aib').value = PRESET_URLS.openai;
  };
  $$('#aip button').forEach(b => b.onclick = () => setProv(b.dataset.v, true));
  setProv(prov, false);
  const aBody = () => ({ ai_provider: prov, ai_key: $('#aik').value, ai_model: $('#aim').value, ai_base_url: $('#aib').value });
  const aMissing = () => prov !== savedProv && !$('#aik').value.trim() && (toast('请填写这个接口的 API Key', 'error'), $('#aik').focus(), true);
  $('#a-save').onclick = async (e) => { if (aMissing()) return; try { await busy(e.currentTarget, aSave); toast('已保存'); if (S.overview) S.overview.ai_ready = !!$('#aik').value; } catch (err) { toast(err.message, 'error'); } };
  $('#a-test').onclick = async (e) => {
    if (aMissing()) return;
    try { const btn = e.currentTarget; await aSave(); const r = await busy(btn, () => api('POST', '/api/settings/test-ai')); if (S.overview) S.overview.ai_ready = true; $('#at').innerHTML = `<div class="note ok">${ficon('check', 16)}<div><b>连接正常</b> · ${esc(r.model)}<br>${esc(r.reply)}</div></div>`; }
    catch (err) { $('#at').innerHTML = `<div class="note err">${ficon('alert', 16)}<div><b>测试失败</b><br><span class="mono" style="font-size:var(--fs-xs);word-break:break-all">${esc(err.message)}</span></div></div>`; }
  };
  $('#e-save').onclick = async (e) => {
    const a = $('#e1').value, b = $('#e2').value;
    if (a.length < 8) return toast('密码至少 8 位', 'error');
    if (a !== b) return toast('两次输入不一致', 'error');
    const body = { enc_password: a }; if ($('#e0')) body.enc_password_old = $('#e0').value;
    try { await busy(e.currentTarget, () => api('PUT', '/api/settings', body)); toast('加密密码已保存'); pageSettings(el); } catch (err) { toast(err.message, 'error'); }
  };
  drawCluster();
  drawUpdate();
  if (s.cluster) setRefresh(() => { if (!layers.length) drawCluster(); }, 5000, el);
  const nBody = () => ({ tg_token: $('#tg-t').value, tg_chat: $('#tg-c').value, webhook: $('#wh').value, notify_success: $('#n-ok').checked, notify_offline: $('#n-off').checked });
  $('#n-save').onclick = async (e) => { try { await busy(e.currentTarget, () => api('PUT', '/api/settings', nBody())); toast('已保存'); } catch (err) { toast(err.message, 'error'); } };
  $('#n-test').onclick = async (e) => { try { await api('PUT', '/api/settings', nBody()); await busy(e.currentTarget, () => api('POST', '/api/settings/test-notify')); toast('测试消息已发送'); } catch (err) { toast(err.message, 'error'); } };
  $('#p-save').onclick = async (e) => { try { await busy(e.currentTarget, () => api('PUT', '/api/settings', { public_url: $('#pub').value })); toast('已保存'); } catch (err) { toast(err.message, 'error'); } };
  $('#pw-save').onclick = async (e) => {
    const a = $('#pw1').value;
    if (a.length < 8) return toast('新密码至少 8 位', 'error');
    if (a !== $('#pw2').value) return toast('两次输入不一致', 'error');
    try { await busy(e.currentTarget, () => api('POST', '/api/settings/password', { old: $('#pw0').value, new: a })); toast('密码已修改，其他设备需要重新登录'); ['#pw0', '#pw1', '#pw2'].forEach(q => $(q).value = ''); } catch (err) { toast(err.message, 'error'); }
  };
}
// agents only have to be updated when the panel needs something they can't do yet
const verNum = (v) => v.split('.').reduce((n, x) => n * 1000 + (+x || 0), 0);
const oldAgent = (a) => a.version && verNum(a.version) < verNum(S.me.min_agent);
const nodeOK = (u) => /^https?:\/\/[\w.\-\[\]:]+$/.test(u);
const cleanURL = (u) => u.trim().replace(/\/+$/, '');
function deployCmd(role, me, peers, secret) {
  let port = '';
  // behind HTTPS the tunnel or proxy on the same machine needs a known port, and nobody else does
  if (role === 'standby') { const u = new URL(me); port = u.protocol === 'http:' ? ` --port ${u.port || 80}` : ' --port 28473 --bind 127.0.0.1'; }
  return `curl -fsSL https://raw.githubusercontent.com/zijin-c/gdrive-backup/main/deploy.sh | $(command -v sudo) bash -s -- --role ${role} --node-url ${me} --peers ${peers.join(',')} --cluster-secret '${secret}'${port}`;
}
const codeBlock = (t, c, i) => `<div class="field"><label>${t}</label><div class="code">${esc(c)}<button class="iconbtn cp" data-cp="${i}" title="复制">${icon('copy', 15)}</button></div></div>`;
const portHelp = (u) => u.startsWith('https:') ? '<div class="help">在这台 VPS 上把域名（Cloudflare Tunnel 或反向代理）指向 <code>http://localhost:28473</code>。</div>' : '';
const secretNote = (more = '') => `<div class="note warn">${ficon('alert', 16)}<div>命令里的集群密钥能读取面板的全部数据，请不要公开。${more}</div></div>`;

async function drawCluster() {
  const box = $('#ha'); if (!box) return;
  let c;
  try { c = await GET('/api/cluster/status'); }
  catch (e) { const l = $('#ha-l') || box; l.innerHTML = `<div class="note err">${ficon('alert', 16)}<div>${esc(e.message)}</div></div>`; return; }
  if (!box.isConnected) return;
  if (!c.enabled) return drawClusterSetup(box);
  if (!$('#ha-l')) { // only the list is refreshed, so that typing in the form is not interrupted
    box.innerHTML = `<div class="small muted">主面板失联约 1 分钟后，备用面板自动接管，各服务器的 Agent 会自动改连。打开任何一台的地址都能使用。</div>
      <div class="list" id="ha-l" style="box-shadow:0 0 0 .5px var(--sep-2)"></div>
      <div class="field"><label>添加备用面板</label>
        <div class="igrp"><input class="inp mono" id="ha-n" placeholder="https://backup3.example.com 或 http://IP:28473"><button class="btn" id="ha-add">添加</button></div>
        <div class="help">填新 VPS 自己的地址，其他面板和所有服务器都要能访问到。如果用 http，请只在内网或 WireGuard / Tailscale 里使用。</div></div>
      <div id="ha-o"></div>`;
    $('#ha-add').onclick = (e) => addNode($('#ha-n').value, e.currentTarget);
    $('#ha-n').onkeydown = (e) => { if (e.key === 'Enter') $('#ha-add').click(); };
  }
  const self = c.nodes.find(n => n.self);
  const fresh = (n) => !n.online && !n.version; // never answered since it was added
  const state = (n) => n.active ? '<span class="pill green">主面板</span>' : n.online ? '<span class="pill blue">备用</span>' : fresh(n) ? '<span class="pill">等待安装</span>' : '<span class="pill red">离线</span>';
  const sub = (n) => fresh(n) ? '还没有连上：' + esc(n.error) : !n.online ? esc(n.error) : n.active ? '负责调度和所有操作' : (n.synced < 0 ? '还没有同步过' : n.synced < 15 ? '数据已同步' : `上次同步在 ${n.synced} 秒前`) + nodeUpdate(n, self);
  const acts = (n) => n.active ? '' : `<div class="acts ha-acts">${n.online && n.synced >= 0 ? `<button class="btn sm" data-ho="${esc(n.url)}">设为主面板</button>` : ''}${!n.online ? `<button class="btn sm" data-cmd="${esc(n.url)}">安装命令</button>` : ''}<button class="btn sm" data-rm="${esc(n.url)}">移除</button></div>`;
  const html = c.nodes.map(n => `<div class="li ha-li"><span class="dot ${n.online ? 'on' : 'off'}"></span><div class="grow" style="min-width:0"><div class="t ell mono" style="font-size:var(--fs-sm)">${esc(n.url)}</div><div class="s">${sub(n)}</div></div><div class="end">${state(n)}</div>${acts(n)}</div>`).join('');
  const l = $('#ha-l');
  if (l.dataset.html === html || l.querySelector('button:disabled')) return; // nothing new, or a click is being handled
  l.dataset.html = html; l.innerHTML = html;
  $$('[data-ho]', l).forEach(b => b.onclick = async () => {
    if (!await confirmDlg({ title: '切换主面板？', body: `<span class="mono">${esc(b.dataset.ho)}</span> 会成为主面板，当前主面板转为备用。正在运行的备份不受影响。`, ok: '切换' })) return;
    try { await busy(b, () => api('POST', '/api/cluster/handover', { url: b.dataset.ho })); toast('已切换'); setTimeout(drawCluster, 4000); }
    catch (e) { toast(e.message, 'error'); }
  });
  $$('[data-cmd]', l).forEach(b => b.onclick = () => addNode(b.dataset.cmd, b));
  $$('[data-rm]', l).forEach(b => b.onclick = async () => {
    if (!await confirmDlg({ title: '移除这台备用面板？', body: `<span class="mono">${esc(b.dataset.rm)}</span> 不再接管，也不再接收 Agent 的连接。那台 VPS 上的面板不会自动停止，它仍保存着数据副本和集群密钥，请到那台机器上停掉并清理。`, ok: '移除', danger: true })) return;
    try { await busy(b, () => api('POST', '/api/cluster/nodes/remove', { url: b.dataset.rm })); toast('已移除'); $('#ha-o').innerHTML = ''; drawCluster(); }
    catch (e) { toast(e.message, 'error'); }
  });
}
// how a standby's build relates to the one of the active panel
function nodeUpdate(n, self) {
  if (n.note) return ' · ' + esc(n.note);
  if (n.commit && self.commit) return n.commit === self.commit ? '' : n.stamp < self.stamp ? ' · 约 1 分钟后自动更新到主面板的版本' : ' · 版本比主面板新';
  return n.version !== self.version ? ` · 版本 ${esc(n.version)} 与主面板不同，请在那台 VPS 上重新运行 deploy.sh` : '';
}
const UPDATE_CMD = 'curl -fsSL https://raw.githubusercontent.com/zijin-c/gdrive-backup/main/deploy.sh | $(command -v sudo) bash';
async function drawUpdate(check = '') {
  const box = $('#upd'); if (!box) return;
  let u, c;
  try { [u, c] = await Promise.all([GET('/api/update' + check), GET('/api/cluster/status')]); }
  catch (e) { box.innerHTML = `<div class="note err">${ficon('alert', 16)}<div>${esc(e.message)}</div></div>`; return; }
  if (!box.isConnected) return;
  const day = (t) => t ? fmt(new Date(t * 1000).toISOString()) : '';
  const line = (t, s, end) => `<div class="li"><div class="grow" style="min-width:0"><div class="t ell">${t}</div><div class="s">${s}</div></div><div class="end">${end}</div></div>`;
  const pill = (cls, t) => `<span class="pill ${cls}">${t}</span>`;
  const self = c.enabled && c.nodes.find(n => n.self);
  const rows = c.enabled ? c.nodes.filter(n => !n.self).map(n => {
    const note = nodeUpdate(n, self).replace(/^ · /, '');
    return line(esc(n.url), n.online ? note || '与主面板版本相同' : '离线，恢复后自动更新', !n.online ? pill('', '离线') : note ? pill('orange', '未同步') : pill('green', '最新'));
  }) : [];
  const AG = { ok: ['green', '最新', 'Agent 是最新的'], pending: ['orange', '等待更新', '空闲时自动更新'], manual: ['orange', '需要重装', '旧版 Agent 不会自动更新，请重新运行一次安装命令'] };
  const ags = u.agents.map(a => { const [cls, t, d] = AG[a.state]; return line(esc(a.name), a.online || a.state === 'manual' ? d : a.state === 'ok' ? d : '离线，上线后自动更新', pill(cls, t)); });
  const list = (rs) => `<div class="list" style="box-shadow:0 0 0 .5px var(--sep-2)">${rs.join('')}</div>`;
  const busyNow = !!u.phase;
  box.innerHTML = `<div class="small muted">更新主面板后，备用面板会在约 1 分钟后跟着更新，各服务器的 Agent 在没有任务运行时自动更新。配置、数据和备份都会保留。</div>
    <div><div style="font-weight:600">当前版本 ${esc(u.version)}${u.commit ? ` <span class="faint mono small">${esc(u.commit.slice(0, 7))}</span>` : ''}</div>${u.stamp ? `<div class="small muted">${day(u.stamp)}</div>` : ''}</div>
    ${!u.supported ? `<div class="note warn">${ficon('alert', 16)}<div>这台面板是在本机编译的，不能在这里更新。在 VPS 上运行一次下面的命令，以后就可以了。</div></div>${codeBlock('更新命令', UPDATE_CMD, 0)}`
    : u.newer ? `<div class="note ${u.bad === u.latest.commit ? 'warn' : 'ok'}">${ficon(u.bad === u.latest.commit ? 'alert' : 'check', 16)}<div><b>${u.bad === u.latest.commit ? '这个版本上次没能正常启动，已退回旧版本' : '有新版本'}</b> ${esc(u.latest.version)} · ${day(u.latest.stamp)}<br>${esc(u.latest.title)}</div></div>` : u.latest ? '<div class="small muted">已经是最新版本。</div>' : ''}
    ${u.check_error || u.error ? `<div class="note err">${ficon('alert', 16)}<div>${esc(u.check_error || '上次更新失败：' + u.error)}</div></div>` : ''}
    ${u.supported ? `<div class="row">${u.newer || busyNow ? `<button class="btn pri" id="upd-go" ${busyNow ? 'disabled' : ''}>${busyNow ? (u.phase === 'download' ? '正在下载…' : '正在重启…') : '立即更新'}</button>` : ''}<button class="btn" id="upd-check" ${busyNow ? 'disabled' : ''}>检查更新</button></div>` : ''}
    ${rows.length ? `<div class="field"><label>备用面板</label>${list(rows)}</div>` : ''}
    ${ags.length ? `<div class="field"><label>服务器 Agent</label>${list(ags)}</div>` : ''}`;
  $$('[data-cp]', box).forEach(b => b.onclick = () => copyText(UPDATE_CMD));
  if ($('#upd-check')) $('#upd-check').onclick = (e) => busy(e.currentTarget, () => drawUpdate('?check=1'));
  if ($('#upd-go')) $('#upd-go').onclick = async (e) => {
    if (UP) return toast('有文件正在上传，请等它完成', 'error');
    const btn = e.currentTarget;
    if (!await confirmDlg({ title: '更新到最新版本？', body: '面板会重启几秒钟。正在运行的备份不受影响，备用面板和 Agent 随后自动更新。', ok: '更新' })) return;
    try { await busy(btn, () => api('POST', '/api/update')); } catch (err) { return toast(err.message, 'error'); }
    drawUpdate('?check=0'); watchUpdate(u.commit);
  };
  if (busyNow) watchUpdate(u.commit);
}
// Waits until the panel answers with another build. It is unreachable for a moment in between.
let updWatch = false;
async function watchUpdate(from) {
  if (updWatch) return;
  updWatch = true;
  let phase = null;
  while ($('#upd')) {
    await new Promise(r => setTimeout(r, 2000));
    let u;
    try { u = await GET('/api/update?check=0'); } catch (e) { if (!S.me) break; continue; }
    if (u.commit !== from) { toast('更新完成'); setTimeout(() => location.reload(), 1200); break; }
    if (u.phase !== phase) { phase = u.phase; drawUpdate('?check=0'); }
    if (!u.phase) break; // failed, the page shows why
  }
  updWatch = false;
}
async function addNode(url, btn) {
  url = cleanURL(url);
  if (!nodeOK(url)) return toast('请填写完整地址，例如 https://backup3.example.com，后面不要带路径', 'error');
  let r;
  try { r = await busy(btn, () => api('POST', '/api/cluster/nodes', { url })); } catch (e) { return toast(e.message, 'error'); }
  const out = $('#ha-o'); if (!out) return;
  const cmd = deployCmd('standby', r.url, r.peers, r.secret);
  out.innerHTML = `<div class="stack">${codeBlock(`在 ${esc(r.url)} 这台 VPS 上运行`, cmd, 0)}${portHelp(r.url)}${secretNote('其他面板不用改，新面板装好后会在上面显示「数据已同步」。')}</div>`;
  $('[data-cp]', out).onclick = () => copyText(cmd);
  $('#ha-n').value = '';
  drawCluster();
}
function drawClusterSetup(box) {
  const secret = [...crypto.getRandomValues(new Uint8Array(24))].map(x => x.toString(16).padStart(2, '0')).join('');
  box.innerHTML = `<div class="small muted">在另一台 VPS 上再装一个面板作备用。它会持续同步这里的数据，这台出故障时自动接管。启用后可以继续添加更多备用。</div>
    <div class="f2"><div class="field"><label>这台面板的地址</label><input class="inp mono" id="ha-a" value="${esc(location.origin)}"></div>
      <div class="field"><label>备用面板的地址</label><input class="inp mono" id="ha-b" placeholder="https://backup2.example.com 或 http://IP:28473"></div></div>
    <div class="help">填两台 VPS 各自的地址，互相之间和所有服务器都要能访问到。如果用 http，请只在内网或 WireGuard / Tailscale 里使用。</div>
    <div id="ha-o"></div>`;
  const draw = () => {
    const [a, b] = ['#ha-a', '#ha-b'].map(q => cleanURL($(q).value));
    if (!nodeOK(a) || !nodeOK(b) || a === b) { $('#ha-o').innerHTML = ''; return; }
    const cmds = [deployCmd('primary', a, [b], secret), deployCmd('standby', b, [a], secret)];
    $('#ha-o').innerHTML = `<div class="stack"><div class="small">先把两条命令都复制保存好再运行：第一条会重启面板，之后这一页会变。</div>${codeBlock('1. 在这台 VPS 上运行（保留现有数据，面板会重启）', cmds[0], 0)}${codeBlock('2. 在备用 VPS 上运行', cmds[1], 1)}${portHelp(b)}${secretNote('面板不在 /opt/gbackup 时，在第一条命令后加 <code>--dir 目录</code>。')}</div>`;
    $$('[data-cp]', box).forEach(x => x.onclick = () => copyText(cmds[+x.dataset.cp]));
  };
  $('#ha-a').oninput = $('#ha-b').oninput = draw;
}
function saDrop() { return `<div class="drop" id="sa-drop">${icon('upload', 28)}<b>拖入服务账号 JSON 密钥</b><span class="small">或点击选择 · 只保存在你的面板服务器上</span><input type="file" id="sa-f" accept=".json,application/json" hidden></div>`; }
function saCard(email, sub, canChange) { return `<div class="list" style="box-shadow:0 0 0 .5px var(--sep-2)"><div class="li"><span class="sq-ic" style="background:var(--green)">${ficon('key', 15)}</span><div class="grow"><div class="t ell" style="font-size:var(--fs-base)">${esc(email)}</div><div class="s">${esc(sub)}</div></div><button class="btn sm" id="sa-cp">复制邮箱</button>${canChange ? '<button class="btn sm" id="sa-ch">更换</button>' : ''}</div></div>`; }
GB.gotoAISettings = () => { S.jumpTo = 'ai'; S.setTab = 'ai'; GB.toggleAI(false); if (here() === '/settings') { $$('.set-nav .li').forEach(a => a.classList.toggle('on', a.dataset.s === 'ai')); $$('.set-sec').forEach(sec => sec.classList.toggle('on', sec.id === 's-ai')); } else go('#/settings'); };

// ================= AI chat bubble =================
const AI_KEY = 'gb-chat';
const AI = { msgs: [], busy: false, ctrl: null, big: false };
try { AI.msgs = JSON.parse(localStorage.getItem(AI_KEY) || '[]'); } catch (e) {}
const saveChat = () => { try { localStorage.setItem(AI_KEY, JSON.stringify(AI.msgs.slice(-40))); } catch (e) {} };

// on phones the button gets out of the way while reading down a list
let lastY = 0;
window.addEventListener('scroll', () => {
  const y = Math.max(0, scrollY);
  if (Math.abs(y - lastY) < 8) return;
  $('#fab')?.classList.toggle('away', y > lastY && y > 40);
  lastY = y;
}, { passive: true });
function renderFab() {
  if ($('#fab')) return;
  const b = document.createElement('button');
  b.className = 'fab'; b.id = 'fab'; b.title = 'AI 助手（Ctrl/⌘ K）';
  b.innerHTML = `<span class="chat-ic">${ficon('sparkle', 26)}</span><span class="x-ic">${icon('x', 22, '', 2.4)}</span>`;
  b.onclick = () => GB.toggleAI();
  document.body.appendChild(b);
}
GB.toggleAI = (force) => {
  const open = force === undefined ? !S.aiOpen : force;
  if (open === S.aiOpen && (open ? $('#chatwin') : !$('#chatwin'))) return;
  S.aiOpen = open;
  const fab = $('#fab');
  if (fab) { fab.classList.toggle('open', open); fab.classList.remove('boing'); void fab.offsetWidth; if (!open) fab.classList.add('boing'); }
  const ex = $('#chatwin');
  if (!open) { if (ex) { ex.classList.add('out'); setTimeout(() => ex.remove(), 280); } return; }
  if (ex) ex.remove();
  const w = document.createElement('div'); w.className = 'chatwin' + (AI.big ? ' big' : ''); w.id = 'chatwin';
  document.body.appendChild(w);
  renderChat(true);
  setTimeout(() => $('#cw-in')?.focus(), 120);
};
GB.askAI = (text) => { GB.toggleAI(true); setTimeout(() => sendAI(text), 150); };

function mdRender(src) {
  const blocks = [];
  let t = String(src || '').replace(/```[\w-]*\n([\s\S]*?)```/g, (_, code) => { blocks.push(code); return `\u0000${blocks.length - 1}\u0000`; });
  t = esc(t);
  const inline = (s) => s.replace(/`([^`]+)`/g, '<code>$1</code>').replace(/\*\*([^*]+)\*\*/g, '<b>$1</b>').replace(/\[([^\]]+)\]\((https?:\/\/[^)\s]+)\)/g, '<a href="$2" target="_blank" rel="noopener">$1</a>');
  const lines = t.split('\n'); const out = []; let i = 0;
  const isBlock = (l) => /^\u0000\d+\u0000$/.test(l.trim());
  while (i < lines.length) {
    const l = lines[i];
    if (isBlock(l)) { out.push(`<pre><code>${esc(blocks[+l.trim().slice(1, -1)])}</code></pre>`); i++; continue; }
    if (/^#{1,4}\s/.test(l)) { out.push(`<h4>${inline(l.replace(/^#+\s/, ''))}</h4>`); i++; continue; }
    if (/^\s*\|.*\|\s*$/.test(l) && i + 1 < lines.length && /^\s*\|?\s*:?-{2,}/.test(lines[i + 1])) {
      const cells = (r) => r.trim().replace(/^\||\|$/g, '').split('|').map(c => inline(c.trim()));
      const head = cells(l); i += 2; const rows = [];
      while (i < lines.length && /^\s*\|.*\|\s*$/.test(lines[i])) rows.push(cells(lines[i++]));
      out.push(`<table><thead><tr>${head.map(h => `<th>${h}</th>`).join('')}</tr></thead><tbody>${rows.map(r => `<tr>${r.map(c => `<td>${c}</td>`).join('')}</tr>`).join('')}</tbody></table>`);
      continue;
    }
    if (/^\s*([-*]|\d+\.)\s/.test(l)) {
      const ordered = /^\s*\d+\./.test(l); const items = [];
      while (i < lines.length && /^\s*([-*]|\d+\.)\s/.test(lines[i])) items.push(inline(lines[i++].replace(/^\s*([-*]|\d+\.)\s/, '')));
      out.push(`<${ordered ? 'ol' : 'ul'}>${items.map(x => `<li>${x}</li>`).join('')}</${ordered ? 'ol' : 'ul'}>`);
      continue;
    }
    if (!l.trim()) { i++; continue; }
    const para = [];
    while (i < lines.length && lines[i].trim() && !/^(#{1,4}\s|\s*([-*]|\d+\.)\s|\s*\|)/.test(lines[i]) && !isBlock(lines[i])) para.push(inline(lines[i++]));
    out.push(`<p>${para.join('<br>')}</p>`);
  }
  return out.join('');
}
const ACT_LABEL = { run_job: '运行任务', set_job_enabled: '定时计划', create_job: '新建任务', update_job: '修改任务', delete_job: '删除任务', restore_snapshot: '还原快照' };
function actionCard(a, mi, pi) {
  const p = a.params || {};
  const rows = Object.entries(p).filter(([, v]) => v !== '' && v !== null && v !== undefined && !(Array.isArray(v) && !v.length)).map(([k, v]) => `<div>${esc(k)}: ${esc(typeof v === 'object' ? JSON.stringify(v) : v)}</div>`).join('');
  const editor = a.action === 'create_job' || a.action === 'update_job';
  const state = a.state;
  return `<div class="act ${state ? 'done' : ''}"><div class="ak">${ficon('bolt', 12)}需要你确认 · ${ACT_LABEL[a.action] || esc(a.action)}</div><div class="at">${esc(a.title)}</div>${a.reason ? `<div class="ar">${esc(a.reason)}</div>` : ''}
    ${rows ? `<div class="ap">${rows}</div>` : ''}
    <div class="ab">${state ? `<span class="res ${state === 'failed' ? 'bad' : ''}">${icon(state === 'failed' ? 'x' : 'check', 14, '', 2.4)}${esc(a.result || (state === 'dismissed' ? '已忽略' : '已执行'))}</span>` :
      `<button class="btn sm ${a.action === 'delete_job' ? 'solid-red' : 'pri'}" data-act="${mi}:${pi}">${editor ? '打开编辑器检查' : '执行'}</button><button class="btn sm gray" data-dis="${mi}:${pi}">忽略</button>`}</div></div>`;
}
function renderChat(scroll, silent = false) {
  const w = $('#chatwin'); if (!w) return;
  const ready = S.overview ? S.overview.ai_ready : true;
  const QS = ['最近有失败的备份吗？原因是什么？', '云盘空间够用吗？哪些占用最多？', '帮我为一台服务器设计备份方案', '总结一下这周的备份情况'];
  const body = AI.msgs.length ? AI.msgs.map((m, mi) => {
    if (m.role === 'user') return `<div class="bub-u">${esc(m.content)}</div>`;
    const parts = m.parts || [];
    const steps = parts.filter(x => x.type === 'step');
    return `<div class="bub-a">
      ${steps.length ? `<div class="steps-log">${steps.map(x => `<div class="step">${x.done ? icon('check', 12, 'ok', 2.6) : '<span class="spin"></span>'}${esc(x.label)}</div>`).join('')}</div>` : ''}
      ${parts.map((x, pi) => x.type === 'text' ? `<div class="txt md">${mdRender(x.text)}</div>` : x.type === 'action' ? actionCard(x.action, mi, pi) : '').join('')}
      ${m.pending && !steps.some(x => !x.done) ? '<div class="typing"><i></i><i></i><i></i></div>' : ''}
      ${m.error ? `<div class="ai-err">${esc(m.error)}${/API Key|设置/.test(m.error) ? ' · <a class="link" onclick="GB.gotoAISettings()">去设置</a>' : ''}</div>` : ''}
    </div>`;
  }).join('') : `<div class="cw-intro"><div class="av">${ficon('sparkle', 30)}</div><h4>你好，我是备份助手</h4><p>可以帮你查任务和日志、分析失败原因、看云盘空间、设计备份方案。改动前我都会先问你。</p>
      ${ready ? '' : `<div class="note warn" style="text-align:left;margin-bottom:14px">${icon('key', 16)}<div>还没有配置 API Key。<a class="link" onclick="GB.gotoAISettings()">去设置</a></div></div>`}
      <div class="qs">${QS.map(q => `<button data-q="${esc(q)}">${esc(q)}</button>`).join('')}</div></div>`;
  let b = $('#cw-b', w);
  if (!b) {
    w.innerHTML = `<div class="cw-head"><span class="av">${ficon('sparkle', 17)}</span><div class="grow"><b>备份助手</b><span class="s" id="cw-st"></span></div>
        <button class="iconbtn" id="cw-new" title="新对话" style="display:none">${icon('newchat', 17)}</button>
        <button class="iconbtn hide-m" id="cw-big" title="放大">${icon('expand', 16)}</button>
        <button class="iconbtn" onclick="GB.toggleAI(false)" title="关闭">${icon('x', 16, '', 2.2)}</button></div>
      <div class="cw-body" id="cw-b"></div>
      <div class="cw-foot"><div class="cw-input"><textarea id="cw-in" rows="1" placeholder="问点什么…"></textarea>
        <button class="send" id="cw-act"></button></div></div>`;
    b = $('#cw-b', w);
    const ta = $('#cw-in', w);
    ta.oninput = () => { ta.style.height = 'auto'; ta.style.height = Math.min(140, ta.scrollHeight) + 'px'; if (!AI.busy) $('#cw-act', w).disabled = !ta.value.trim(); };
    ta.onkeydown = (e) => { if (e.key === 'Enter' && !e.shiftKey && !e.isComposing) { e.preventDefault(); sendAI(ta.value); } };
    $('#cw-new', w).onclick = () => { AI.msgs = []; saveChat(); renderChat(false, true); };
    $('#cw-big', w).onclick = () => { AI.big = !AI.big; w.classList.toggle('big', AI.big); renderChat(true, true); };
  }
  $('#cw-st', w).textContent = AI.busy ? '正在思考…' : '随时为你服务';
  $('#cw-new', w).style.display = AI.msgs.length && !AI.busy ? '' : 'none';
  const bg = $('#cw-big', w);
  bg.title = AI.big ? '缩小' : '放大';
  bg.innerHTML = icon(AI.big ? 'shrink' : 'expand', 16);
  const ta = $('#cw-in', w), ab = $('#cw-act', w);
  ta.disabled = AI.busy;
  if (AI.busy) {
    ta.value = ''; ta.style.height = 'auto';
    ab.title = '停止'; ab.style.background = 'var(--label)'; ab.disabled = false;
    ab.innerHTML = icon('x', 14, '', 3);
    ab.onclick = () => AI.ctrl && AI.ctrl.abort();
  } else {
    ab.title = '发送'; ab.style.background = ''; ab.disabled = !ta.value.trim();
    ab.innerHTML = icon('send', 16, '', 2.6);
    ab.onclick = () => sendAI(ta.value);
  }
  b.classList.toggle('no-anim', silent);
  b.innerHTML = body;
  if (scroll) b.scrollTop = b.scrollHeight;
  $$('[data-q]', b).forEach(x => x.onclick = () => sendAI(x.dataset.q));
  $$('[data-act]', b).forEach(x => x.onclick = () => runAction(x.dataset.act, x));
  $$('[data-dis]', b).forEach(x => x.onclick = () => { const [mi, pi] = x.dataset.dis.split(':').map(Number); AI.msgs[mi].parts[pi].action.state = 'dismissed'; saveChat(); renderChat(false, true); });
}
async function sendAI(text) {
  text = String(text || '').trim();
  if (!text || AI.busy) return;
  AI.msgs.push({ role: 'user', content: text });
  const m = { role: 'assistant', parts: [], pending: true };
  AI.msgs.push(m);
  AI.busy = true; renderChat(true);
  const history = AI.msgs.slice(0, -1).map(x => x.role === 'user' ? { role: 'user', content: x.content } : {
    role: 'assistant',
    content: (x.parts || []).map(p => p.type === 'text' ? p.text : p.type === 'action' ? `[已提出操作建议：${p.action.title}${p.action.state ? '（用户' + (p.action.state === 'dismissed' ? '忽略了' : '已执行') + '）' : ''}]` : '').filter(Boolean).join('\n'),
  }).filter(x => x.content);
  AI.ctrl = new AbortController();
  const doneSteps = () => m.parts.forEach(p => { if (p.type === 'step') p.done = true; });
  try {
    const r = await fetch('/api/ai/chat', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ messages: history }), signal: AI.ctrl.signal, credentials: 'same-origin' });
    if (r.status === 401) { showLogin(); return; }
    if (!r.ok) { let e = `请求失败（${r.status}）`; try { e = (await r.json()).error || e; } catch (x) {} throw new Error(e); }
    const reader = r.body.getReader(); const dec = new TextDecoder(); let buf = '';
    for (;;) {
      const { value, done } = await reader.read();
      if (done) break;
      buf += dec.decode(value, { stream: true });
      let nl;
      while ((nl = buf.indexOf('\n')) >= 0) {
        const line = buf.slice(0, nl).trim(); buf = buf.slice(nl + 1);
        if (!line) continue;
        let ev; try { ev = JSON.parse(line); } catch (x) { continue; }
        if (ev.t === 'step') { doneSteps(); m.parts.push({ type: 'step', label: ev.label }); }
        else if (ev.t === 'text') { doneSteps(); m.parts.push({ type: 'text', text: ev.text }); }
        else if (ev.t === 'action') m.parts.push({ type: 'action', action: ev.action });
        else if (ev.t === 'error') m.error = ev.error;
        renderChat(true, true);
      }
    }
  } catch (e) { m.error = e.name === 'AbortError' ? '已停止' : e.message; }
  finally { doneSteps(); m.pending = false; AI.busy = false; AI.ctrl = null; saveChat(); renderChat(true, true); setTimeout(() => $('#cw-in')?.focus(), 30); }
}
async function runAction(key, btn) {
  const [mi, pi] = key.split(':').map(Number);
  const a = AI.msgs[mi].parts[pi].action, p = a.params || {};
  const finish = (state, result) => { a.state = state; a.result = result; saveChat(); renderChat(false, true); };
  try {
    switch (a.action) {
      case 'run_job': { const r = await busy(btn, () => api('POST', `/api/jobs/${p.job_id}/run`)); finish('done', '已开始运行'); GB.showRun(r.id); break; }
      case 'set_job_enabled': { const j = (await GET('/api/jobs/' + p.job_id)).job; await busy(btn, () => api('PUT', '/api/jobs/' + p.job_id, { ...j, enabled: !!p.enabled })); finish('done', p.enabled ? '计划已启用' : '计划已暂停'); router(); break; }
      case 'delete_job': { if (!await confirmDlg({ title: '删除这个任务？', body: '云盘里的快照会保留。', ok: '删除', danger: true })) return; await api('DELETE', '/api/jobs/' + p.job_id); finish('done', '已删除'); router(); break; }
      case 'restore_snapshot': GB.restore(p.job_id, p.snapshot, { target: p.target, agent_id: p.agent_id }); finish('done', '已打开还原窗口'); break;
      case 'create_job': { const { job_id, ...rest } = p; GB.editJob(null, rest); finish('done', '已在编辑器中打开'); break; }
      case 'update_job': { const { job_id, ...rest } = p; GB.editJob(job_id, rest); finish('done', '已在编辑器中打开'); break; }
      default: toast('不支持的操作', 'error');
    }
  } catch (e) { finish('failed', e.message); }
}

// ================= boot =================
async function boot() {
  try { S.me = await GET('/api/me'); } catch (e) { return; }
  renderShell();
  GET('/api/overview').then(updateTop).catch(() => {});
  if (!S.storage) loadStorage();
  router();
}
boot();
})();
