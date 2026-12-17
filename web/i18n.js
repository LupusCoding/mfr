// All user-visible strings live here. To add a language, add a locale
// key to MESSAGES and point LANG at it; missing keys fall back to
// English. Feed contents are never translated.
'use strict';

const MESSAGES = {
  en: {
    'sync.now': 'Sync now',
    'sync.done': 'Sync complete',
    'sync.failed': 'Sync failed',
    'theme.system': 'Theme: system',
    'theme.light': 'Theme: light',
    'theme.dark': 'Theme: dark',
    'feeds.urlPlaceholder': 'https://example.com/feed.xml',
    'feeds.add': 'Add feed',
    'feeds.remove': 'Remove feed',
    'feeds.empty': 'No feeds yet — add one above.',
    'feeds.all': 'All feeds',
    'entries.empty': 'No entries.',
    'entries.untitled': 'Untitled',
    'reader.empty': 'Select an entry to read.',
    'reader.noDate': 'No date',
    'toast.addFailed': 'Could not add feed',
    'toast.loadFailed': 'Could not load data',
    'toast.removeFailed': 'Could not remove feed',
    'toast.markFailed': 'Could not update read state',
    'toast.generic': 'Something went wrong',
  },
};

// Future languages switch here, e.g. based on navigator.language once
// MESSAGES holds more than English.
const LANG = 'en';

function t(key) {
  const table = MESSAGES[LANG] || MESSAGES.en;
  if (table[key] !== undefined) return table[key];
  if (MESSAGES.en[key] !== undefined) return MESSAGES.en[key];
  return key;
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
