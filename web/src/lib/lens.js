// A glass "lens" that marks the chosen item of a list and glides to the next
// one when the choice changes. The lens is one absolutely placed element
// that moves by transform only, with no blur of its own, so moving it costs
// the browser almost nothing.
//
//   <nav use:lens={{ key: page, selector: '[aria-current="page"]' }}>
//
// key: anything that changes when the choice does; selector: finds the
// chosen item among the node's descendants. With nothing found the lens fades.
export function lens(node, params) {
  // the markup may hold its own <span class="lens">; otherwise make one
  let el = node.querySelector(':scope > .lens');
  const made = !el;
  if (made) {
    el = document.createElement('span');
    el.className = 'lens';
    el.setAttribute('aria-hidden', 'true');
    node.prepend(el);
  }

  let shown = false;
  let current = params;

  function place() {
    const item = node.querySelector(current.selector);
    if (!item) {
      if (shown) el.classList.remove('shown');
      shown = false;
      return;
    }
    const nr = node.getBoundingClientRect();
    const ir = item.getBoundingClientRect();
    const x = ir.left - nr.left - node.clientLeft + node.scrollLeft;
    const y = ir.top - nr.top - node.clientTop + node.scrollTop;
    const set = () => {
      el.style.transform = `translate(${x}px, ${y}px)`;
      el.style.width = `${ir.width}px`;
      el.style.height = `${ir.height}px`;
    };
    if (!shown) {
      // appear where the item is, then fade in: no flight from the corner
      el.classList.add('still');
      set();
      void el.offsetWidth;
      el.classList.remove('still');
      el.classList.add('shown');
      shown = true;
    } else {
      set();
    }
  }

  // rows come and go (search, collapse, a test finishing) and the page
  // reflows: keep the lens on its item
  const ro = new ResizeObserver(() => place());
  ro.observe(node);
  // the lens's own class changes are mutations too: ignore them, or it loops
  const mo = new MutationObserver((records) => {
    if (records.some((r) => r.target !== el)) queueMicrotask(place);
  });
  mo.observe(node, { childList: true, subtree: true, attributes: true, attributeFilter: ['class', 'aria-current', 'aria-pressed'] });
  queueMicrotask(place);

  return {
    update(p) {
      current = p;
      queueMicrotask(place);
    },
    destroy() {
      ro.disconnect();
      mo.disconnect();
      if (made) el.remove();
    },
  };
}
