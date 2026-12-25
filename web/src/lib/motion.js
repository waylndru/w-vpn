// The app's motion, for Svelte transitions. The same values live in
// style.css as --t-* and --ease*, so CSS and JS motion feel like one thing.
//
//   fast    120 ms  press, hover
//   mid     220 ms  pop-ups, fades, page change
//   reveal  320 ms  things opening and closing in height, rows reordering
//   slow    420 ms  the lens, connecting
export const T = { fast: 120, mid: 220, reveal: 320, slow: 420 };

// cubic-bezier(x1, y1, x2, y2) as an easing function of t in [0, 1]
function bezier(x1, y1, x2, y2) {
  const cx = 3 * x1, bx = 3 * (x2 - x1) - cx, ax = 1 - cx - bx;
  const cy = 3 * y1, by = 3 * (y2 - y1) - cy, ay = 1 - cy - by;
  const x = (t) => ((ax * t + bx) * t + cx) * t;
  const y = (t) => ((ay * t + by) * t + cy) * t;
  const dx = (t) => (3 * ax * t + 2 * bx) * t + cx;
  return (p) => {
    if (p <= 0) return 0;
    if (p >= 1) return 1;
    let t = p;
    for (let i = 0; i < 6; i++) {
      const d = dx(t);
      if (Math.abs(d) < 1e-6) break;
      t -= (x(t) - p) / d;
    }
    return y(Math.min(1, Math.max(0, t)));
  };
}

export const ease = bezier(0.2, 0.8, 0.2, 1); // --ease
export const spring = bezier(0.34, 1.3, 0.64, 1); // --ease-spring: a slight overshoot

const reduced = () => matchMedia('(prefers-reduced-motion: reduce)').matches;

// a duration, or zero when the system asks for less motion
export function ms(duration) {
  return reduced() ? 0 : duration;
}

// transition params in one go: m(T.mid) or m(T.slow, spring, { y: 12 })
export function m(duration, easing = ease, extra = {}) {
  return { duration: ms(duration), easing, ...extra };
}

// Keep the page still below an element that changes height while it is
// scrolled partly out of view (the status card: the balancer list comes and
// goes when switching servers). Each change in height is paid back with the
// same scroll, once, before the frame is painted. Scrolling never changes the
// card's height, so the correction cannot feed back on itself. The browser's
// own scroll anchoring is off (style.css), so it corrects the same change only
// at the end of the page: a shorter page pulls the scroll back by itself, and
// that part is not paid a second time.
export function steadyBelow(node) {
  let last = node.getBoundingClientRect().height;
  let y = window.scrollY;
  // where the page stood before the card changed: a scroll seen while a change
  // waits for the observer is the browser's own
  const seen = () => {
    if (node.getBoundingClientRect().height === last) y = window.scrollY;
  };
  const ro = new ResizeObserver(() => {
    const r = node.getBoundingClientRect();
    const delta = r.height - last;
    last = r.height;
    const pulled = Math.min(0, Math.max(delta, window.scrollY - y));
    // at the top of the page the change is in view: let it move things
    if (delta && r.top + pulled < 0) window.scrollBy(0, delta - pulled);
    y = window.scrollY;
  });
  ro.observe(node);
  window.addEventListener('scroll', seen, { passive: true });
  return {
    destroy() {
      ro.disconnect();
      window.removeEventListener('scroll', seen);
    },
  };
}
