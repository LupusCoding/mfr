'use strict';

// --- Go bridge -----------------------------------------------------
// Go binds window.mfr as one async function taking a method name;
// wrap it in the method-shaped API the rest of the code uses.
const rpc = window.mfr;
window.mfr = {
  listFeeds: () => rpc('listFeeds'),
  listFolders: () => rpc('listFolders'),
  listEntries: (filter) => rpc('listEntries', filter || {}),
  getEntry: (id) => rpc('getEntry', id),
  addFeed: (url, name, filter, folderId, filterContent) =>
    rpc('addFeed', url, name, filter, folderId || 0, !!filterContent),
  updateFeed: (id, name, filter, folderId, filterContent) =>
    rpc('updateFeed', id, name, filter, folderId || 0, !!filterContent),
  removeFeed: (id) => rpc('removeFeed', id),
  createFolder: (parentId, name) => rpc('createFolder', parentId, name),
  renameFolder: (id, name) => rpc('renameFolder', id, name),
  deleteFolder: (id) => rpc('deleteFolder', id),
  countFolderFeeds: (id) => rpc('countFolderFeeds', id),
  markRead: (ids, read) => rpc('markRead', ids, read),
  markFeedRead: (feedId) => rpc('markFeedRead', feedId),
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
  folders: [], // {id, parentId, name}; the invisible root is not listed
  rootId: 1, // id of the root folder, from listFolders
  collapsed: new Set(), // folder ids collapsed this session; default expanded
  entries: [],
  feedId: 0, // 0 = all feeds
  query: '', // active entry search over the current view; '' = plain list
  entryId: 0, // currently open entry
  currentEntry: null, // detail of the open entry (from getEntry)
  lastSyncAt: 0, // epoch ms of the last reported sync
  feedModalId: 0, // 0 = add mode, otherwise the feed being edited
  filterContentByDefault: false, // settings default, pre-checks the box in add mode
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

// loadSettings applies the saved theme once the settings are in and
// caches the content-filter default the feed dialog pre-checks in
// add mode. A failure leaves the system theme in effect and the
// default off — both are safe fallbacks, so it never retries.
async function loadSettings() {
  try {
    const res = await window.mfr.settingsGet();
    if (!themePicked && res.theme) applyTheme(res.theme);
    state.filterContentByDefault = !!res.filterContentByDefault;
  } catch (err) {
    // stays on the system theme, default off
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

// byDisplayName and byFolderName order the sidebar tree: feeds and
// folders are listed alphabetically at every level.
function byDisplayName(a, b) {
  return displayName(a).toLowerCase().localeCompare(displayName(b).toLowerCase());
}

function byFolderName(a, b) {
  return a.name.toLowerCase().localeCompare(b.name.toLowerCase());
}

// foldersIn lists a level's folders, alphabetically.
function foldersIn(parentId) {
  return state.folders.filter((f) => f.parentId === parentId).sort(byFolderName);
}

// rootFeeds lists the feeds placed nowhere: their folder is the
// root, or a folder that no longer exists — a feed must never fall
// out of the sidebar.
function rootFeeds() {
  const known = new Set(state.folders.map((f) => f.id));
  return state.feeds.filter((f) => !known.has(f.folderId)).sort(byDisplayName);
}

function feedsIn(folderId) {
  return state.feeds.filter((f) => f.folderId === folderId).sort(byDisplayName);
}

// folderUnreadSet marks the folder rows whose subtree holds an
// unread feed: the folder itself and, one level up, its parent — a
// dot shows where new entries wait without counting them twice.
function folderUnreadSet() {
  const byID = new Map(state.folders.map((f) => [f.id, f]));
  const unread = new Set();
  for (const feed of state.feeds) {
    if (feed.unread <= 0) continue;
    const folder = byID.get(feed.folderId);
    if (!folder) continue; // root feeds have no folder row
    unread.add(folder.id);
    if (folder.parentId !== state.rootId) unread.add(folder.parentId);
  }
  return unread;
}

function feedRow(feed) {
  const li = document.createElement('li');
  li.className = 'feed-item' + (feed.id === state.feedId ? ' selected' : '');

  const btn = document.createElement('button');
  btn.type = 'button';
  btn.className = 'feed-btn';
  btn.addEventListener('click', () => selectFeed(feed.id));

  // A failed feed gets a warning mark and a muted name — no
  // underline, which would read as a hyperlink. The row's tooltip
  // carries the error text itself.
  if (feed.lastError) {
    li.classList.add('feed-error');
    li.title = feed.lastError;
    const mark = document.createElement('span');
    mark.className = 'feed-error-mark';
    mark.textContent = '\u26A0';
    btn.appendChild(mark);
  }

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

  return li;
}

// folderRow builds a folder's own row. Clicking it collapses or
// expands the folder — folders are pure grouping, never a selection,
// so the row carries no unread badge of its own beyond the dot.
function folderRow(folder, unread) {
  const li = document.createElement('li');
  li.className = 'folder-item';

  const btn = document.createElement('button');
  btn.type = 'button';
  btn.className = 'folder-btn';
  const open = !state.collapsed.has(folder.id);
  btn.setAttribute('aria-expanded', String(open));

  const arrow = document.createElement('span');
  arrow.className = 'folder-arrow';
  arrow.textContent = open ? '\u25BE' : '\u25B8';
  btn.appendChild(arrow);

  if (unread.has(folder.id)) {
    const dot = document.createElement('span');
    dot.className = 'folder-dot';
    btn.appendChild(dot);
  }

  const name = document.createElement('span');
  name.className = 'folder-name';
  name.textContent = folder.name;
  btn.appendChild(name);

  btn.addEventListener('click', () => toggleFolder(folder.id));
  li.appendChild(btn);
  return li;
}

// appendFolder adds a folder row and, unless it is collapsed, its
// children beneath it: feeds first, then subfolders, each
// alphabetically — one nesting level below root.
function appendFolder(parent, folder, unread) {
  const li = folderRow(folder, unread);
  if (!state.collapsed.has(folder.id)) {
    const children = document.createElement('ul');
    children.className = 'folder-children';
    for (const feed of feedsIn(folder.id)) children.appendChild(feedRow(feed));
    for (const sub of foldersIn(folder.id)) appendFolder(children, sub, unread);
    li.appendChild(children);
  }
  parent.appendChild(li);
}

function toggleFolder(id) {
  if (state.collapsed.has(id)) state.collapsed.delete(id);
  else state.collapsed.add(id); // session-only: folders reopen expanded
  renderFeeds();
}

function renderFeeds() {
  const list = document.getElementById('feed-list');
  list.textContent = '';
  const unread = folderUnreadSet();
  for (const feed of rootFeeds()) list.appendChild(feedRow(feed));
  for (const folder of foldersIn(state.rootId)) appendFolder(list, folder, unread);
  document.getElementById('feeds-empty').hidden = state.feeds.length > 0;
}

// errorReason trims the redundant "fetch: <url>: " prefix from a
// stored error: inside the feed's own list the URL already sits in
// the heading. Anything else is shown as stored.
function errorReason(feed) {
  const prefix = 'fetch: ' + feed.url + ': ';
  return feed.lastError.indexOf(prefix) === 0
    ? feed.lastError.slice(prefix.length)
    : feed.lastError;
}

// renderSyncError states why the open feed's last sync failed,
// right under the heading. It reads feed.lastError, so the store
// clearing the error on a successful sync hides the line again —
// no extra plumbing; the sidebar hover tooltip keeps the raw text.
function renderSyncError(feed) {
  const box = document.getElementById('entries-error');
  const reason = feed && feed.lastError;
  box.hidden = !reason;
  if (reason) {
    box.textContent = '\u26A0 ' + t('sync.failed') + ': ' + errorReason(feed);
  }
}

function renderEntries() {
  const heading = document.getElementById('entries-heading');
  const active = state.feeds.find((f) => f.id === state.feedId);
  heading.textContent = state.feedId === 0 ? t('feeds.all') : displayName(active);
  renderSyncError(active);
  // All feeds has no single opened feed to act on.
  document.getElementById('mark-feed-read-btn').hidden = state.feedId === 0;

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
  const empty = document.getElementById('entries-empty');
  empty.textContent = state.query ? t('entries.noMatches') : t('entries.empty');
  empty.hidden = state.entries.length > 0;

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
  const [feedsRes, foldersRes] = await Promise.all([
    window.mfr.listFeeds(),
    window.mfr.listFolders(),
  ]);
  state.feeds = feedsRes.feeds;
  state.folders = foldersRes.folders || [];
  state.rootId = foldersRes.rootId || state.rootId;
  renderFeeds();
}

async function refreshEntries() {
  const res = await window.mfr.listEntries({ feedId: state.feedId, query: state.query });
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

// markFeedRead flips every unread row of the open feed in one click.
// Badges and rows reload from the store — both change server-side,
// unlike toggleRead's local flip.
async function markFeedRead() {
  if (state.feedId === 0) return; // All feeds has no single target
  try {
    await window.mfr.markFeedRead(state.feedId);
    if (state.currentEntry && state.currentEntry.feedId === state.feedId) {
      state.currentEntry.isRead = true;
      updateReaderActions(); // the reader button must follow
    }
    await refreshFeeds();
    await refreshEntries();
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

// fillFolderSelect fills the feed dialog's folder picker: "No
// folder" first, then every top-level folder with its subfolders in
// an optgroup. Root feeds and feeds whose folder vanished both land
// on "No folder".
function fillFolderSelect(select, selectedId) {
  select.textContent = '';
  const none = document.createElement('option');
  none.value = '0';
  none.textContent = t('feeds.noFolder');
  select.appendChild(none);
  for (const top of foldersIn(state.rootId)) {
    const group = document.createElement('optgroup');
    group.label = top.name;
    const self = document.createElement('option');
    self.value = String(top.id);
    self.textContent = top.name;
    group.appendChild(self);
    for (const sub of foldersIn(top.id)) {
      const opt = document.createElement('option');
      opt.value = String(sub.id);
      opt.textContent = sub.name;
      group.appendChild(opt);
    }
    select.appendChild(group);
  }
  const want = selectedId && selectedId !== state.rootId ? String(selectedId) : '0';
  select.value = want;
  if (select.selectedIndex < 0) select.value = '0';
}

function openFeedModal(feed) {
  state.feedModalId = feed ? feed.id : 0;
  const editing = !!feed;
  document.getElementById('feed-modal-title').textContent = t(editing ? 'feeds.edit' : 'feeds.add');
  const url = document.getElementById('feed-modal-url');
  url.value = feed ? feed.url : '';
  url.readOnly = editing;
  document.getElementById('feed-modal-name').value = feed ? feed.name || '' : '';
  fillFolderSelect(document.getElementById('feed-modal-folder'), feed ? feed.folderId : 0);
  document.getElementById('feed-modal-filter').value = feed ? feed.filter || '' : '';
  // Add mode pre-checks the box when the settings default is on;
  // edit mode always shows the stored per-feed flag.
  document.getElementById('feed-modal-filter-content').checked =
    editing ? !!feed.filterContent : state.filterContentByDefault;
  updateFilterContentEnabled();
  document.getElementById('feed-modal').hidden = false;
  (editing ? document.getElementById('feed-modal-name') : url).focus();
}

// updateFilterContentEnabled greys the content-match box while the
// filter field is empty: there is no text to match content against.
// The checked value is kept, so retyping the filter restores the
// user's choice instead of silently clearing it on save.
function updateFilterContentEnabled() {
  const hasFilter = document.getElementById('feed-modal-filter').value.trim() !== '';
  document.getElementById('feed-modal-filter-content').disabled = !hasFilter;
}

function closeFeedModal() {
  document.getElementById('feed-modal').hidden = true;
}

async function saveFeedModal(event) {
  event.preventDefault();
  const url = document.getElementById('feed-modal-url').value.trim();
  const name = document.getElementById('feed-modal-name').value.trim();
  const filter = document.getElementById('feed-modal-filter').value.trim();
  const folderId = Number(document.getElementById('feed-modal-folder').value) || 0;
  const filterContent = document.getElementById('feed-modal-filter-content').checked;
  const editing = state.feedModalId;
  try {
    if (editing) await window.mfr.updateFeed(editing, name, filter, folderId, filterContent);
    else await window.mfr.addFeed(url, name, filter, folderId, filterContent);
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

// --- folders modal --------------------------------------------------
// Create, rename, and delete live in one dialog off the sidebar.
// Renaming edits inline in the list; deleting always goes through
// the confirmation modal, which shows the feed count first.

let pendingDeleteId = 0; // folder awaiting confirmation, 0 = none

// duplicateFolder recognizes the store's ErrFolderExists the same
// way duplicateSubscription does: the bridge delivers errors as
// text, and TestDispatch_CreateFolder_Duplicate_ErrorMessage-
// RecognizableByUI pins the phrase on the Go side.
function duplicateFolder(err) {
  const msg = String((err && err.message) || err);
  return msg.indexOf('folder already exists') !== -1;
}

function openFoldersModal() {
  renderFoldersManage();
  fillFolderParentSelect();
  document.getElementById('folders-modal').hidden = false;
  document.getElementById('folder-name').focus();
}

function closeFoldersModal() {
  document.getElementById('folders-modal').hidden = true;
}

function closeFolderConfirm() {
  document.getElementById('folder-confirm-modal').hidden = true;
  pendingDeleteId = 0;
}

// reloadFolderUI refreshes the sidebar tree and everything the open
// manage dialog shows after a folder changed.
async function reloadFolderUI() {
  await refreshFeeds();
  renderFoldersManage();
  fillFolderParentSelect();
}

function renderFoldersManage() {
  const list = document.getElementById('folders-list');
  list.textContent = '';
  for (const top of foldersIn(state.rootId)) {
    list.appendChild(manageRow(top, false));
    for (const sub of foldersIn(top.id)) list.appendChild(manageRow(sub, true));
  }
  document.getElementById('folders-empty').hidden = state.folders.length > 0;
}

function manageRow(folder, nested) {
  const li = document.createElement('li');
  li.className = 'folder-manage-item' + (nested ? ' nested' : '');

  const name = document.createElement('span');
  name.className = 'folder-manage-name';
  name.textContent = folder.name;
  li.appendChild(name);

  const rename = document.createElement('button');
  rename.type = 'button';
  rename.className = 'btn';
  rename.textContent = t('folders.rename');
  rename.addEventListener('click', () => beginRename(folder, li));
  li.appendChild(rename);

  const remove = document.createElement('button');
  remove.type = 'button';
  remove.className = 'btn';
  remove.textContent = t('folders.delete');
  remove.addEventListener('click', () => askDeleteFolder(folder));
  li.appendChild(remove);

  return li;
}

// beginRename swaps the row's label for an input: Enter or the
// check saves, Escape or the cross cancels, both staying inside the
// dialog.
function beginRename(folder, li) {
  li.textContent = '';
  li.classList.add('renaming');

  const input = document.createElement('input');
  input.type = 'text';
  input.value = folder.name;
  input.className = 'folder-rename-input';
  li.appendChild(input);

  const save = document.createElement('button');
  save.type = 'button';
  save.className = 'btn';
  save.textContent = '\u2713';
  save.title = t('common.save');
  li.appendChild(save);

  const cancel = document.createElement('button');
  cancel.type = 'button';
  cancel.className = 'btn';
  cancel.textContent = '\u2717';
  cancel.title = t('common.cancel');
  li.appendChild(cancel);

  const done = () => renderFoldersManage();

  const submit = async () => {
    const name = input.value.trim();
    if (!name || name === folder.name) {
      done();
      return;
    }
    try {
      await window.mfr.renameFolder(folder.id, name);
    } catch (err) {
      toast(duplicateFolder(err) ? 'folders.exists' : 'folders.renameFailed');
    }
    done();
  };

  save.addEventListener('click', submit);
  cancel.addEventListener('click', done);
  input.addEventListener('keydown', (event) => {
    if (event.key === 'Enter') {
      event.preventDefault();
      submit();
    } else if (event.key === 'Escape') {
      event.stopPropagation(); // cancel the edit, keep the dialog
      done();
    }
  });
  input.focus();
  input.select();
}

// askDeleteFolder counts the subtree's feeds before anything is
// removed, so the confirmation modal can say exactly what a delete
// would take with it.
async function askDeleteFolder(folder) {
  let res;
  try {
    res = await window.mfr.countFolderFeeds(folder.id);
  } catch (err) {
    toast('toast.loadFailed');
    return;
  }
  pendingDeleteId = folder.id;
  const text =
    res.feeds === 0
      ? t('folders.deleteConfirmEmpty', { name: folder.name })
      : res.feeds === 1
        ? t('folders.deleteConfirmOne', { name: folder.name })
        : t('folders.deleteConfirmN', { name: folder.name, n: res.feeds });
  document.getElementById('folder-confirm-text').textContent = text;
  document.getElementById('folder-confirm-modal').hidden = false;
  document.getElementById('folder-confirm-cancel').focus();
}

async function confirmDeleteFolder() {
  const id = pendingDeleteId;
  if (!id) return;
  try {
    await window.mfr.deleteFolder(id);
  } catch (err) {
    toast('folders.deleteFailed'); // nothing changed; stay open
    return;
  }
  closeFolderConfirm();
  await refreshFeeds(); // the sidebar loses the folder and its feeds
  // The open selection may have been one of the deleted feeds: reset
  // it before refreshEntries, or the heading would look up a feed
  // that is gone.
  if (state.feedId !== 0 && !state.feeds.some((f) => f.id === state.feedId)) {
    state.feedId = 0;
    state.entryId = 0;
    hideReader();
  }
  await refreshEntries();
  renderFoldersManage();
  fillFolderParentSelect();
}

// fillFolderParentSelect offers top-level folders only: subfolders
// cannot become parents, which is what keeps the tree one level deep.
function fillFolderParentSelect() {
  const select = document.getElementById('folder-parent');
  const prev = select.value;
  select.textContent = '';
  const top = document.createElement('option');
  top.value = '0';
  top.textContent = t('folders.topLevel');
  select.appendChild(top);
  for (const folder of foldersIn(state.rootId)) {
    const opt = document.createElement('option');
    opt.value = String(folder.id);
    opt.textContent = folder.name;
    select.appendChild(opt);
  }
  select.value = prev || '0';
  if (select.selectedIndex < 0) select.value = '0';
}

async function createFolderFromModal(event) {
  event.preventDefault();
  const name = document.getElementById('folder-name').value.trim();
  const parentId = Number(document.getElementById('folder-parent').value) || 0;
  if (!name) return;
  try {
    await window.mfr.createFolder(parentId, name);
  } catch (err) {
    toast(duplicateFolder(err) ? 'folders.exists' : 'folders.createFailed');
    return;
  }
  document.getElementById('folder-name').value = '';
  await reloadFolderUI();
}

// --- settings modal ------------------------------------------------

// anyModalOpen reports whether a modal is in front of the app, so
// shortcuts stay out of the way while one is up.
function anyModalOpen() {
  return (
    !document.getElementById('settings-modal').hidden ||
    !document.getElementById('export-modal').hidden ||
    !document.getElementById('feed-modal').hidden ||
    !document.getElementById('folders-modal').hidden ||
    !document.getElementById('folder-confirm-modal').hidden
  );
}

async function openSettings() {
  const modal = document.getElementById('settings-modal');
  try {
    const res = await window.mfr.settingsGet();
    document.getElementById('setting-interval').value = res.syncIntervalMinutes;
    document.getElementById('setting-retention').value = res.retentionDays;
    document.getElementById('setting-loadold').checked = !!res.loadOldEntries;
    document.getElementById('setting-filter-content').checked = !!res.filterContentByDefault;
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
    filterContentByDefault: document.getElementById('setting-filter-content').checked,
  };
  try {
    await window.mfr.settingsSave(req);
    state.filterContentByDefault = req.filterContentByDefault; // add mode sees it at once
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
  document.getElementById('feed-modal-filter').addEventListener('input', updateFilterContentEnabled);
  document.getElementById('feed-modal').addEventListener('click', (event) => {
    if (event.target.id === 'feed-modal') closeFeedModal(); // backdrop
  });

  document.getElementById('manage-folders-btn').addEventListener('click', openFoldersModal);
  document.getElementById('folder-create-form').addEventListener('submit', createFolderFromModal);
  document.getElementById('folders-close').addEventListener('click', closeFoldersModal);
  document.getElementById('folders-modal').addEventListener('click', (event) => {
    if (event.target.id === 'folders-modal') closeFoldersModal(); // backdrop
  });
  document.getElementById('folder-confirm-cancel').addEventListener('click', closeFolderConfirm);
  document.getElementById('folder-confirm-delete').addEventListener('click', confirmDeleteFolder);
  document.getElementById('folder-confirm-modal').addEventListener('click', (event) => {
    if (event.target.id === 'folder-confirm-modal') closeFolderConfirm(); // backdrop
  });

  document.getElementById('settings-btn').addEventListener('click', openSettings);
  document.getElementById('settings-form').addEventListener('submit', saveSettings);
  document.getElementById('settings-cancel').addEventListener('click', closeSettings);
  document.getElementById('settings-modal').addEventListener('click', (event) => {
    if (event.target.id === 'settings-modal') closeSettings(); // backdrop
  });

  document.getElementById('reader-star').addEventListener('click', toggleStar);
  document.getElementById('reader-unread').addEventListener('click', toggleRead);
  document.getElementById('mark-feed-read-btn').addEventListener('click', markFeedRead);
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

  // Search box: debounce so typing stays responsive, and below two
  // characters the list stays unfiltered — a single letter matches
  // almost everything and would flicker on every keystroke.
  const search = document.getElementById('entry-search');
  let searchTimer = 0;
  search.addEventListener('input', () => {
    const q = search.value.trim();
    state.query = q.length >= 2 ? q : '';
    clearTimeout(searchTimer);
    searchTimer = setTimeout(refreshEntries, 150);
  });
  search.addEventListener('keydown', (event) => {
    if (event.key !== 'Escape') return;
    search.value = '';
    if (state.query !== '') {
      state.query = '';
      refreshEntries(); // the browser's own clear does not fire 'input'
    }
    search.blur();
  });

  document.addEventListener('keydown', (event) => {
    if (event.key === 'Escape') {
      // The confirmation modal sits on top of the manage dialog:
      // Escape closes only the frontmost layer.
      if (!document.getElementById('folder-confirm-modal').hidden) {
        closeFolderConfirm();
        return;
      }
      closeFolderConfirm();
      closeFoldersModal();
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
      case '/':
        event.preventDefault();
        search.focus();
        search.select();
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
    .then(loadSettings)
    .catch(() => toast('toast.loadFailed'));
}

init();
