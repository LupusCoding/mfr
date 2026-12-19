'use strict';

// --- Go bridge -----------------------------------------------------
// Go binds window.mfr as one async function taking a method name;
// wrap it in the method-shaped API the rest of the code uses.
const rpc = window.mfr;
window.mfr = {
  listFeeds: () => rpc('listFeeds'),
  listEntries: (filter) => rpc('listEntries', filter || {}),
  getEntry: (id) => rpc('getEntry', id),
  addFeed: (url, name, filter) => rpc('addFeed', url, name, filter),
  updateFeed: (id, name, filter) => rpc('updateFeed', id, name, filter),
  removeFeed: (id) => rpc('removeFeed', id),
  markRead: (ids, read) => rpc('markRead', ids, read),
  starEntry: (id, starred) => rpc('starEntry', id, starred),
  openExternal: (url) => rpc('openExternal', url),
  syncNow: () => rpc('syncNow'),
  syncStatus: () => rpc('syncStatus'),
  settingsGet: () => rpc('settingsGet'),
  settingsSave: (req) => rpc('settingsSave', req),
  setTheme: (theme) => rpc('setTheme', theme),
  importOPML: (text) => rpc('importOPML', text),
  exportOPML: () => rpc('exportOPML'),
};

const state = {
  feeds: [],
  entries: [],
  feedId: 0, // 0 = all feeds
  entryId: 0, // currently open entry
  currentEntry: null, // detail of the open entry (from getEntry)
  lastSyncAt: 0, // epoch ms of the last reported sync
  feedModalId: 0, // 0 = add mode, otherwise the feed being edited
};

// --- theme ---------------------------------------------------------
// Cycles system → light → dark. The choice persists through the
// bridge into config.json: the webview serves the page from an
// opaque origin where localStorage throws, so storage-based
// persistence silently never worked.
const THEMES = ['system', 'light', 'dark'];
let currentTheme = 'system';
let themePicked = false; // a click beats a still-in-flight load

function applyTheme(theme) {
  currentTheme = theme;
  const root = document.documentElement;
  if (theme === 'system') root.removeAttribute('data-theme');
  else root.setAttribute('data-theme', theme);
  const btn = document.getElementById('theme-btn');
  btn.textContent = theme === 'light' ? '\u2600' : theme === 'dark' ? '\u263E' : '\u25D0';
  btn.title = t('theme.' + theme);
}

async function cycleTheme() {
  const next = THEMES[(THEMES.indexOf(currentTheme) + 1) % THEMES.length];
  themePicked = true;
  applyTheme(next);
  try {
    await window.mfr.setTheme(next);
  } catch (err) {
    toast('toast.themeFailed'); // the mode still applies this session
  }
}

// loadTheme applies the saved theme once the settings are in. It is
// cosmetic: a failure leaves the system theme in effect.
async function loadTheme() {
  try {
    const res = await window.mfr.settingsGet();
    if (!themePicked && res.theme) applyTheme(res.theme);
  } catch (err) {
    // stays on the system theme
  }
}

// --- toast ---------------------------------------------------------
let toastTimer = 0;

function toast(key, params) {
  const el = document.getElementById('toast');
  el.textContent = t(key, params);
  el.hidden = false;
  clearTimeout(toastTimer);
  toastTimer = setTimeout(() => {
    el.hidden = true;
  }, 3000);
}

// --- formatting ----------------------------------------------------

function formatDate(iso) {
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return '';
  return d.toLocaleDateString(undefined, { year: 'numeric', month: 'short', day: 'numeric' });
}

// --- rendering -----------------------------------------------------

// displayName prefers the user-set name, then the title the feed
// itself reports, then the URL: a sidebar entry always shows
// something identifiable.
function displayName(feed) {
  return feed.name || feed.title || feed.url;
}

function renderFeeds() {
  const list = document.getElementById('feed-list');
  list.textContent = '';
  for (const feed of state.feeds) {
    const li = document.createElement('li');
    li.className = 'feed-item' + (feed.id === state.feedId ? ' selected' : '');
    if (feed.lastError) {
      li.classList.add('feed-error');
      li.title = feed.lastError;
    }

    const btn = document.createElement('button');
    btn.type = 'button';
    btn.className = 'feed-btn';
    btn.addEventListener('click', () => selectFeed(feed.id));

    const name = document.createElement('span');
    name.className = 'feed-name';
    name.textContent = displayName(feed);
    btn.appendChild(name);

    if (feed.unread > 0) {
      const badge = document.createElement('span');
      badge.className = 'feed-unread';
      badge.textContent = String(feed.unread);
      btn.appendChild(badge);
    }
    li.appendChild(btn);

    const edit = document.createElement('button');
    edit.type = 'button';
    edit.className = 'feed-edit';
    edit.textContent = '\u270E';
    edit.title = t('feeds.edit');
    edit.addEventListener('click', () => openFeedModal(feed));
    li.appendChild(edit);

    const remove = document.createElement('button');
    remove.type = 'button';
    remove.className = 'feed-remove';
    remove.textContent = '\u00D7';
    remove.title = t('feeds.remove');
    remove.addEventListener('click', () => removeFeed(feed.id));
    li.appendChild(remove);

    list.appendChild(li);
  }
  document.getElementById('feeds-empty').hidden = state.feeds.length > 0;
}

function renderEntries() {
  const heading = document.getElementById('entries-heading');
  const active = state.feeds.find((f) => f.id === state.feedId);
  heading.textContent = state.feedId === 0 ? t('feeds.all') : displayName(active);

  const list = document.getElementById('entry-list');
  list.textContent = '';
  for (const entry of state.entries) {
    const li = document.createElement('li');
    li.className = 'entry-item';
    if (!entry.isRead) li.classList.add('unread');
    if (entry.starred) li.classList.add('starred');
    if (entry.id === state.entryId) li.classList.add('selected');
    li.addEventListener('click', () => openEntry(entry.id));

    const title = document.createElement('div');
    title.className = 'entry-title';
    title.textContent = entry.title || t('entries.untitled');

    const meta = document.createElement('div');
    meta.className = 'entry-meta';
    const parts = [];
    if (state.feedId === 0) {
      const feed = state.feeds.find((f) => f.id === entry.feedId);
      if (feed) parts.push(displayName(feed));
    }
    if (entry.author) parts.push(entry.author);
    if (entry.publishedAt) parts.push(formatDate(entry.publishedAt));
    meta.textContent = parts.join(' \u00B7 ');

    li.append(title, meta);
    list.appendChild(li);
  }
  document.getElementById('entries-empty').hidden = state.entries.length > 0;

  const selected = list.querySelector('.entry-item.selected');
  if (selected) selected.scrollIntoView({ block: 'nearest' });
}

function showReader(entry) {
  document.getElementById('reader-empty').hidden = true;
  document.getElementById('reader').hidden = false;
  document.getElementById('reader-title').textContent = entry.title || t('entries.untitled');
  document.getElementById('reader-meta').textContent = [
    entry.author,
    entry.publishedAt ? formatDate(entry.publishedAt) : '',
  ]
    .filter(Boolean)
    .join(' \u00B7 ');
  // contentHtml is sanitized by Go (bluemonday) before it gets here.
  document.getElementById('reader-body').innerHTML = entry.contentHtml || '';
  updateReaderActions();
}

function hideReader() {
  document.getElementById('reader').hidden = true;
  document.getElementById('reader-empty').hidden = false;
  state.currentEntry = null;
}

// updateReaderActions syncs the reader toolbar with the open entry:
// the star glyph and the read/unread label follow its state.
function updateReaderActions() {
  const entry = state.currentEntry;
  if (!entry) return;
  const star = document.getElementById('reader-star');
  star.textContent = entry.starred ? '\u2605' : '\u2606';
  star.title = t(entry.starred ? 'entries.unstar' : 'entries.star');
  star.setAttribute('aria-pressed', String(entry.starred));
  const unread = document.getElementById('reader-unread');
  unread.textContent = t(entry.isRead ? 'entries.markUnread' : 'entries.markRead');
  // No link to open (some feeds omit it) keeps the button inert
  // instead of failing on click.
  document.getElementById('reader-open').disabled = !entry.link;
}

// --- actions -------------------------------------------------------

async function refreshFeeds() {
  const res = await window.mfr.listFeeds();
  state.feeds = res.feeds;
  renderFeeds();
}

async function refreshEntries() {
  const res = await window.mfr.listEntries({ feedId: state.feedId });
  state.entries = res.entries;
  renderEntries();
}

async function selectFeed(id) {
  state.feedId = id;
  state.entryId = 0;
  hideReader();
  renderFeeds();
  await refreshEntries();
}

async function openEntry(id) {
  try {
    const res = await window.mfr.getEntry(id);
    const entry = res.entry;
    state.entryId = id;
    state.currentEntry = entry;
    showReader(entry);
    renderEntries(); // show the selection right away
    if (!entry.isRead) {
      await window.mfr.markRead([id], true);
      // Reflect the read state in the local list state: it is what
      // renderEntries reads, and the next server refresh may be
      // minutes away (the background sync).
      entry.isRead = true;
      const listed = state.entries.find((e) => e.id === id);
      if (listed) listed.isRead = true;
      await refreshFeeds(); // badges come from the store
      renderEntries();
      updateReaderActions();
    }
  } catch (err) {
    toast('toast.loadFailed');
  }
}

async function removeFeed(id) {
  try {
    await window.mfr.removeFeed(id);
    if (state.feedId === id) {
      state.feedId = 0;
      state.entryId = 0;
      hideReader();
    }
    await refreshFeeds();
    await refreshEntries();
  } catch (err) {
    toast('toast.removeFailed');
  }
}

async function syncNow() {
  try {
    await window.mfr.syncNow();
  } catch (err) {
    toast('toast.generic');
  }
}

// --- keyboard -------------------------------------------------------

// moveSelection walks the entry list and opens the entry it lands on,
// the same as clicking it.
function moveSelection(delta) {
  if (state.entries.length === 0) return;
  let idx = state.entries.findIndex((e) => e.id === state.entryId);
  idx = Math.min(Math.max(idx + delta, 0), state.entries.length - 1);
  openEntry(state.entries[idx].id);
}

async function toggleRead() {
  const entry = state.currentEntry;
  if (!entry) return;
  try {
    const read = !entry.isRead;
    await window.mfr.markRead([entry.id], read);
    entry.isRead = read;
    const listed = state.entries.find((e) => e.id === entry.id);
    if (listed) listed.isRead = read;
    renderEntries();
    updateReaderActions();
    await refreshFeeds(); // badges come from the store
  } catch (err) {
    toast('toast.markFailed');
  }
}

// toggleStar flags the open entry as worth keeping: the star shows
// instead of the unread dot and shields the entry from pruning.
async function toggleStar() {
  const entry = state.currentEntry;
  if (!entry) return;
  try {
    const starred = !entry.starred;
    await window.mfr.starEntry(entry.id, starred);
    entry.starred = starred;
    const listed = state.entries.find((e) => e.id === entry.id);
    if (listed) listed.starred = starred;
    renderEntries();
    updateReaderActions();
  } catch (err) {
    toast('toast.starFailed');
  }
}

// openExternal hands a URL to the default browser through Go, which
// validates the scheme — feed content never reaches the OS unchecked.
async function openExternal(url) {
  if (!url) return;
  try {
    await window.mfr.openExternal(url);
  } catch (err) {
    toast('toast.openFailed');
  }
}

async function importOPML(file) {
  try {
    const text = await file.text();
    const res = await window.mfr.importOPML(text);
    toast('toast.importDone', { added: res.added, skipped: res.skipped });
    await refreshFeeds();
    await window.mfr.syncNow(); // imported feeds have no entries yet
  } catch (err) {
    toast('toast.importFailed');
  }
}

// --- export modal --------------------------------------------------
// The webview has no file-download handler, so the document is shown
// for the user to copy instead of being saved behind their back.

function openExportModal(text) {
  const ta = document.getElementById('export-text');
  ta.value = text;
  document.getElementById('export-modal').hidden = false;
  ta.focus();
  ta.select();
}

function closeExportModal() {
  document.getElementById('export-modal').hidden = true;
}

async function exportOPML() {
  try {
    const res = await window.mfr.exportOPML();
    openExportModal(res.opml);
  } catch (err) {
    toast('toast.loadFailed');
  }
}

// --- feed modal ----------------------------------------------------
// Shared by the "Add feed" button and the per-feed pencil. In edit
// mode the URL is read-only: watermark and read state belong to the
// subscription, so changing it would silently start a new feed.

function openFeedModal(feed) {
  state.feedModalId = feed ? feed.id : 0;
  const editing = !!feed;
  document.getElementById('feed-modal-title').textContent = t(editing ? 'feeds.edit' : 'feeds.add');
  const url = document.getElementById('feed-modal-url');
  url.value = feed ? feed.url : '';
  url.readOnly = editing;
  document.getElementById('feed-modal-name').value = feed ? feed.name || '' : '';
  document.getElementById('feed-modal-filter').value = feed ? feed.filter || '' : '';
  document.getElementById('feed-modal').hidden = false;
  (editing ? document.getElementById('feed-modal-name') : url).focus();
}

function closeFeedModal() {
  document.getElementById('feed-modal').hidden = true;
}

async function saveFeedModal(event) {
  event.preventDefault();
  const url = document.getElementById('feed-modal-url').value.trim();
  const name = document.getElementById('feed-modal-name').value.trim();
  const filter = document.getElementById('feed-modal-filter').value.trim();
  const editing = state.feedModalId;
  try {
    if (editing) await window.mfr.updateFeed(editing, name, filter);
    else await window.mfr.addFeed(url, name, filter);
    closeFeedModal();
    await refreshFeeds();
    renderEntries(); // the heading may show the renamed feed
    if (!editing) await window.mfr.syncNow(); // fills title and entries
  } catch (err) {
    // Stay open so the values can be corrected — changing the name
    // or filter is exactly how an exact-duplicate error resolves.
    toast(duplicateSubscription(err)
      ? 'toast.feedExists'
      : editing ? 'toast.updateFailed' : 'toast.addFailed');
  }
}

// duplicateSubscription recognizes the store's ErrFeedExists. The
// bridge delivers Go errors as text, so the message is matched
// against the phrase TestDispatch_AddFeed_Duplicate_ErrorMessage-
// RecognizableByUI pins down on the Go side.
function duplicateSubscription(err) {
  const msg = String((err && err.message) || err);
  return msg.indexOf('feed already exists') !== -1;
}

// --- settings modal ------------------------------------------------

// anyModalOpen reports whether a modal is in front of the app, so
// shortcuts stay out of the way while one is up.
function anyModalOpen() {
  return (
    !document.getElementById('settings-modal').hidden ||
    !document.getElementById('export-modal').hidden ||
    !document.getElementById('feed-modal').hidden
  );
}

async function openSettings() {
  const modal = document.getElementById('settings-modal');
  try {
    const res = await window.mfr.settingsGet();
    document.getElementById('setting-interval').value = res.syncIntervalMinutes;
    document.getElementById('setting-retention').value = res.retentionDays;
    document.getElementById('setting-loadold').checked = !!res.loadOldEntries;
  } catch (err) {
    toast('toast.loadFailed');
    return;
  }
  modal.hidden = false;
  document.getElementById('setting-interval').focus();
}

function closeSettings() {
  document.getElementById('settings-modal').hidden = true;
}

async function saveSettings(event) {
  event.preventDefault();
  const req = {
    syncIntervalMinutes: Number(document.getElementById('setting-interval').value),
    retentionDays: Number(document.getElementById('setting-retention').value),
    loadOldEntries: document.getElementById('setting-loadold').checked,
  };
  try {
    await window.mfr.settingsSave(req);
    toast('settings.saved');
    closeSettings();
  } catch (err) {
    toast('settings.saveFailed');
  }
}

// --- last synced ---------------------------------------------------

function renderLastSynced() {
  const el = document.getElementById('last-synced');
  if (!state.lastSyncAt) {
    el.hidden = true;
    return;
  }
  const mins = Math.floor((Date.now() - state.lastSyncAt) / 60000);
  let when;
  if (mins < 1) when = t('time.justNow');
  else if (mins < 60) when = t('time.minutesAgo', { n: mins });
  else if (mins < 60 * 24) when = t('time.hoursAgo', { n: Math.floor(mins / 60) });
  else when = t('time.daysAgo', { n: Math.floor(mins / (60 * 24)) });
  el.textContent = t('sync.lastSynced', { when });
  el.hidden = false;
}

// refreshSyncStatus shows the last sync time on startup, before any
// sync-done event has fired. It is cosmetic: failures leave the
// indicator hidden instead of interrupting the app.
async function refreshSyncStatus() {
  try {
    const res = await window.mfr.syncStatus();
    if (res.lastSyncedAt) {
      state.lastSyncAt = Date.parse(res.lastSyncedAt);
      renderLastSynced();
    }
  } catch (err) {
    // cosmetic only
  }
}

// --- events from Go ------------------------------------------------

window.__mfr_emit = (event, data) => {
  if (event !== 'sync-done') return;
  state.lastSyncAt = Date.now();
  renderLastSynced();
  if (data && data.error) toast('sync.failed');
  else toast('sync.done');
  refreshFeeds()
    .then(refreshEntries)
    .catch(() => toast('toast.loadFailed'));
};

// --- initialization ------------------------------------------------

function init() {
  applyTranslations();
  applyTheme(currentTheme); // glyph and title until settings load

  document.getElementById('theme-btn').addEventListener('click', cycleTheme);

  document.getElementById('sync-btn').addEventListener('click', syncNow);

  document.getElementById('add-feed-btn').addEventListener('click', () => openFeedModal(null));
  document.getElementById('feed-form').addEventListener('submit', saveFeedModal);
  document.getElementById('feed-cancel').addEventListener('click', closeFeedModal);
  document.getElementById('feed-modal').addEventListener('click', (event) => {
    if (event.target.id === 'feed-modal') closeFeedModal(); // backdrop
  });

  document.getElementById('settings-btn').addEventListener('click', openSettings);
  document.getElementById('settings-form').addEventListener('submit', saveSettings);
  document.getElementById('settings-cancel').addEventListener('click', closeSettings);
  document.getElementById('settings-modal').addEventListener('click', (event) => {
    if (event.target.id === 'settings-modal') closeSettings(); // backdrop
  });

  document.getElementById('reader-star').addEventListener('click', toggleStar);
  document.getElementById('reader-unread').addEventListener('click', toggleRead);
  document.getElementById('reader-open').addEventListener('click', () => {
    openExternal(state.currentEntry ? state.currentEntry.link : '');
  });

  document.getElementById('settings-import').addEventListener('click', () => {
    document.getElementById('import-file').click();
  });

  document.getElementById('import-file').addEventListener('change', (event) => {
    const file = event.target.files[0];
    event.target.value = '';
    if (file) importOPML(file);
  });

  document.getElementById('settings-export').addEventListener('click', exportOPML);
  document.getElementById('export-close').addEventListener('click', closeExportModal);
  document.getElementById('export-modal').addEventListener('click', (event) => {
    if (event.target.id === 'export-modal') closeExportModal(); // backdrop
  });

  document.addEventListener('keydown', (event) => {
    if (event.key === 'Escape') {
      closeSettings();
      closeExportModal();
      closeFeedModal();
      return;
    }
    // Never hijack typing, modifier combos, or keys behind a modal.
    if (anyModalOpen()) return;
    if (event.ctrlKey || event.metaKey || event.altKey) return;
    const el = event.target;
    if (el.closest && el.closest('input, textarea, select, [contenteditable]')) return;
    switch (event.key) {
      case 'j':
        event.preventDefault();
        moveSelection(1);
        break;
      case 'k':
        event.preventDefault();
        moveSelection(-1);
        break;
      case 'm':
        event.preventDefault();
        toggleRead();
        break;
      case 's':
        event.preventDefault();
        toggleStar();
        break;
      case 'r':
        event.preventDefault();
        syncNow();
        break;
    }
  });

  // Links inside articles would navigate the whole window away from
  // the app; open them externally instead, through the same
  // scheme-validating bridge call as the reader's open button.
  document.getElementById('reader-body').addEventListener('click', (event) => {
    const link = event.target.closest('a[href]');
    if (!link) return;
    event.preventDefault();
    openExternal(link.href);
  });

  setInterval(renderLastSynced, 30000); // keep "x min ago" fresh

  refreshFeeds()
    .then(refreshEntries)
    .then(refreshSyncStatus)
    .then(loadTheme)
    .catch(() => toast('toast.loadFailed'));
}

init();
