/* Convert UTC text inside time[data-abs] elements to the visitor's local time.
 * Keeps the original UTC label in title and as the no-JS fallback. */
(function () {
  'use strict';
  if (typeof Intl === 'undefined' || !Intl.DateTimeFormat) { return; }
  var fmt;
  try {
    fmt = new Intl.DateTimeFormat(undefined, {
      year: 'numeric',
      month: 'short',
      day: 'numeric',
      hour: 'numeric',
      minute: '2-digit',
      timeZoneName: 'short'
    });
  } catch (e) {
    return;
  }
  function convert() {
    document.querySelectorAll('time[data-abs]').forEach(function (el) {
      var raw = el.getAttribute('datetime');
      if (!raw) { return; }
      var d = new Date(raw);
      if (isNaN(d.getTime())) { return; }
      if (!el.getAttribute('title')) {
        el.setAttribute('title', el.textContent.trim());
      }
      el.textContent = fmt.format(d);
    });
  }
  if (document.readyState === 'loading') {
    document.addEventListener('DOMContentLoaded', convert);
  } else {
    convert();
  }
})();
