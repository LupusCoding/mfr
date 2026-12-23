// All user-visible strings live here. To add a language, add a locale
// key to MESSAGES and point LANG at it; missing keys fall back to
// English. Feed contents are never translated.
'use strict';

const MESSAGES = {
  en: {
    'sync.now': 'Sync now',
    'sync.done': 'Sync complete',
    'sync.failed': 'Sync failed',
    'sync.lastSynced': 'Last synced {when}',
    'time.justNow': 'just now',
    'time.minutesAgo': '{n} min ago',
    'time.hoursAgo': '{n} h ago',
    'time.daysAgo': '{n} d ago',
    'theme.system': 'Theme: system',
    'theme.light': 'Theme: light',
    'theme.dark': 'Theme: dark',
    'feeds.urlPlaceholder': 'https://example.com/feed.xml',
    'feeds.urlLabel': 'Feed URL',
    'feeds.nameLabel': 'Display name',
    'feeds.namePlaceholder': 'Optional — defaults to the feed title',
    'feeds.filterLabel': 'Title filter',
    'feeds.filterContent': 'Also match content',
    'feeds.filterNote':
      'Only entries whose title contains this text are stored (ignoring case) — with "Also match content" checked, the entry content counts too. Leave empty to keep everything.',
    'feeds.add': 'Add feed',
    'feeds.edit': 'Edit feed',
    'feeds.remove': 'Remove feed',
    'feeds.empty': 'No feeds yet — add one above.',
    'feeds.all': 'All feeds',
    'feeds.folderLabel': 'Folder',
    'feeds.noFolder': 'No folder',
    'folders.manage': 'Manage folders',
    'folders.nameLabel': 'Folder name',
    'folders.namePlaceholder': 'e.g. Security',
    'folders.parentLabel': 'Location',
    'folders.topLevel': 'Top level',
    'folders.create': 'Create',
    'folders.rename': 'Rename',
    'folders.delete': 'Delete',
    'folders.empty': 'No folders yet.',
    'folders.deleteTitle': 'Delete folder',
    'folders.deleteConfirmEmpty': 'Delete the empty folder "{name}"?',
    'folders.deleteConfirmOne': 'Delete "{name}" and its 1 feed?',
    'folders.deleteConfirmN': 'Delete "{name}" and its {n} feeds?',
    'folders.exists': 'A folder with this name already exists here',
    'folders.createFailed': 'Could not create folder',
    'folders.renameFailed': 'Could not rename folder',
    'folders.deleteFailed': 'Could not delete folder',
    'entries.empty': 'No entries.',
    'entries.searchPlaceholder': 'Search entries…',
    'entries.noMatches': 'No entries match the search.',
    'entries.untitled': 'Untitled',
    'entries.star': 'Star this entry',
    'entries.unstar': 'Unstar this entry',
    'entries.markUnread': 'Mark unread',
    'entries.markRead': 'Mark read',
    'entries.markFeedRead': 'Mark all as read',
    'reader.empty': 'Select an entry to read.',
    'reader.openInBrowser': 'Open in browser',
    'opml.import': 'Import OPML',
    'opml.export': 'Export OPML',
    'opml.exportTitle': 'OPML export',
    'common.close': 'Close',
    'common.cancel': 'Cancel',
    'common.save': 'Save',
    'settings.title': 'Settings',
    'settings.syncInterval': 'Sync interval (minutes)',
    'settings.retentionDays': 'Keep entries for (days)',
    'settings.retentionNote': 'Entries older than this are deleted on every sync. 1–90 days.',
    'settings.loadOldEntries': 'Load old entries on sync',
    'settings.loadOldNote':
      'Off: syncs only load entries newer than the newest one you already have. On: older entries within the keep window are fetched too and marked as read.',
    'settings.filterContentDefault': 'Content filter on by default for new feeds',
    'settings.filterContentDefaultNote':
      'Pre-checks "Also match content" when adding a feed. Existing feeds keep their current behaviour — enable it per feed in the edit dialog.',
    'settings.save': 'Save',
    'settings.saved': 'Settings saved',
    'settings.saveFailed': 'Could not save settings',
    'toast.addFailed': 'Could not add feed',
    'toast.updateFailed': 'Could not update feed',
    'toast.feedExists': 'This exact subscription already exists',
    'toast.loadFailed': 'Could not load data',
    'toast.removeFailed': 'Could not remove feed',
    'toast.markFailed': 'Could not update read state',
    'toast.starFailed': 'Could not update star',
    'toast.openFailed': 'Could not open link',
    'toast.themeFailed': 'Could not save theme',
    'toast.importDone': 'Imported {added} feeds, skipped {skipped}',
    'toast.importFailed': 'Could not import OPML',
    'toast.generic': 'Something went wrong',
  },
};

// Future languages switch here, e.g. based on navigator.language once
// MESSAGES holds more than English.
const LANG = 'en';

// t returns the translated string for key. params replaces {name}
// placeholders, e.g. t('toast.importDone', {added: 3, skipped: 1}).
function t(key, params) {
  const table = MESSAGES[LANG] || MESSAGES.en;
  let text = table[key];
  if (text === undefined) text = MESSAGES.en[key];
  if (text === undefined) return key;
  if (params) {
    for (const [name, value] of Object.entries(params)) {
      text = text.replace('{' + name + '}', String(value));
    }
  }
  return text;
}

// Fills every element carrying a translation attribute. Dynamic content
// calls t() directly when it is built.
function applyTranslations() {
  document.querySelectorAll('[data-i18n]').forEach((el) => {
    el.textContent = t(el.dataset.i18n);
  });
  document.querySelectorAll('[data-i18n-placeholder]').forEach((el) => {
    el.placeholder = t(el.dataset.i18nPlaceholder);
  });
  document.querySelectorAll('[data-i18n-title]').forEach((el) => {
    el.title = t(el.dataset.i18nTitle);
  });
}
