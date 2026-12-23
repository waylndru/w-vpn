// navigator.clipboard exists only on https and localhost, and a router is
// opened by plain http: there the old way, through a selected text field.
export async function copyText(text) {
  if (navigator.clipboard) return navigator.clipboard.writeText(text);
  const el = document.createElement('textarea');
  el.value = text;
  el.style.cssText = 'position:fixed;opacity:0';
  document.body.append(el);
  el.select();
  const done = document.execCommand('copy');
  el.remove();
  if (!done) throw new Error('The browser did not allow copying');
}
