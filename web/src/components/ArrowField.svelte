<script>
  // The page's backdrop: the logo's arrows flying across the screen, drawn on
  // one canvas behind everything, so the glass panels have something alive to
  // blur. Two moods, one per theme:
  //   flight (dark): few big muted arrows rising at different angles, in depth;
  //   weave (light): many small blue arrows on the four diagonals, crossing
  //     each other; each wears a thin outline of the page colour, so where two
  //     cross, the one on top cuts a gap in the one below, as in a woven knot.
  // 30 frames a second at most, nothing while the tab is hidden, and a still
  // picture when the system asks for less motion.
  import { onMount } from 'svelte';

  let { mode = 'flight' } = $props();
  let canvas;

  const FRAME_MS = 1000 / 30;
  const MOODS = {
    flight: {
      // the logo's three blues, as on the dark ground: navy lifted a little so it shows
      colors: ['74 163 234', '31 95 174', '44 92 160'],
      // far arrows are small, slow and faint; near ones big, faster, brighter
      depths: [
        { size: 0.6, speed: 16, alpha: 0.24 },
        { size: 1, speed: 26, alpha: 0.34 },
        { size: 1.6, speed: 40, alpha: 0.44 },
      ],
      len: [130, 240],
      perArea: 80000,
      count: [7, 18],
      // up, leaning left or right up to 60 degrees, like the logo's three
      heading: () => -Math.PI / 2 + (Math.random() * 2 - 1) * (Math.PI / 3),
      tail: 0, // the shaft fades out to nothing toward the tail
      outline: 0,
      fadeIn: 0,
    },
    weave: {
      // the logo's light and mid blue, and a paler sky blue between them
      colors: ['74 163 234', '31 95 174', '120 186 240'],
      depths: [
        { size: 0.8, speed: 22, alpha: 0.75 },
        { size: 1, speed: 28, alpha: 0.85 },
        { size: 1.2, speed: 34, alpha: 0.95 },
      ],
      len: [38, 70],
      perArea: 24000,
      count: [16, 64],
      // the four diagonals, a little loose, so paths cross in X's
      heading: () => (Math.PI / 4) * (1 + 2 * Math.floor(Math.random() * 4)) + (Math.random() * 2 - 1) * 0.2,
      tail: 0.45, // a lighter tail, still solid
      outline: 3, // the gap one arrow cuts in another, px
      fadeIn: 1.2, // s: new arrows ease in rather than pop at the edge
    },
  };

  onMount(() => {
    const mood = MOODS[mode] || MOODS.flight;
    const ctx = canvas.getContext('2d');
    const still = matchMedia('(prefers-reduced-motion: reduce)');
    let w = 0;
    let h = 0;
    let arrows = [];
    let raf = 0;
    let last = 0;
    let ground = '';

    const rand = (a, b) => a + Math.random() * (b - a);
    const pick = (list) => list[Math.floor(Math.random() * list.length)];

    // A new arrow on a path across the screen. With `anywhere` it is already
    // somewhere on screen (the first picture is full); otherwise it starts
    // outside the edge it flies in through, aimed at a point on screen.
    function spawn(anywhere, depth) {
      const d = depth || pick(mood.depths);
      const len = rand(mood.len[0], mood.len[1]) * d.size;
      const a = {
        depth: d,
        len,
        shaft: len * (mode === 'weave' ? 0.22 : 0.16),
        color: pick(mood.colors),
        angle: mood.heading(),
        turn: rand(-0.012, 0.012), // a slow drift, so paths bend a little
        speed: d.speed * rand(0.8, 1.2),
        age: anywhere ? 99 : 0,
        x: 0,
        y: 0,
      };
      if (anywhere) {
        a.x = rand(0, w);
        a.y = rand(0, h);
        return a;
      }
      const tx = rand(0.1, 0.9) * w;
      const ty = rand(0.1, 0.9) * h;
      const back = Math.hypot(w, h) * 0.6 + len;
      a.x = tx - Math.cos(a.angle) * back;
      a.y = ty - Math.sin(a.angle) * back;
      return a;
    }

    function resize() {
      const dpr = Math.min(devicePixelRatio || 1, 1.5);
      const sameWidth = w === innerWidth;
      w = innerWidth;
      h = innerHeight;
      canvas.width = Math.round(w * dpr);
      canvas.height = Math.round(h * dpr);
      canvas.style.width = w + 'px';
      canvas.style.height = h + 'px';
      ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
      ground = getComputedStyle(document.documentElement).getPropertyValue('--bg').trim() || '#fff';
      // a phone's toolbar showing or hiding changes only the height: keep the flight
      if (sameWidth && arrows.length) return draw();
      const [min, max] = mood.count;
      const count = Math.max(min, Math.min(max, Math.round((w * h) / mood.perArea)));
      arrows = Array.from({ length: count }, () => spawn(true));
      // far ones first, so near ones pass over them
      arrows.sort((p, q) => p.depth.size - q.depth.size);
      draw();
    }

    // the logo's arrow: a thick shaft and a wide head, the tip at (x, y)
    function shape(len, shaft) {
      const head = shaft * 2.7;
      const headLen = shaft * 1.9;
      ctx.beginPath();
      ctx.moveTo(0, 0);
      ctx.lineTo(-headLen, head / 2);
      ctx.lineTo(-headLen, shaft / 2);
      ctx.lineTo(-len, shaft / 2);
      ctx.lineTo(-len, -shaft / 2);
      ctx.lineTo(-headLen, -shaft / 2);
      ctx.lineTo(-headLen, -head / 2);
      ctx.closePath();
    }

    function drawArrow(a) {
      const fade = mood.fadeIn ? Math.min(1, a.age / mood.fadeIn) : 1;
      const alpha = a.depth.alpha * fade * fade * (3 - 2 * fade); // smoothstep in
      if (alpha <= 0) return;
      ctx.save();
      ctx.translate(a.x, a.y);
      ctx.rotate(a.angle);
      shape(a.len, a.shaft);
      if (mood.outline) {
        // the page colour around it: it cuts a clean gap in whatever it crosses
        ctx.globalAlpha = fade;
        ctx.lineJoin = 'round';
        ctx.lineWidth = mood.outline * 2;
        ctx.strokeStyle = ground;
        ctx.stroke();
        ctx.globalAlpha = 1;
      }
      const g = ctx.createLinearGradient(-a.len, 0, 0, 0);
      g.addColorStop(0, `rgb(${a.color} / ${alpha * mood.tail})`);
      g.addColorStop(0.55, `rgb(${a.color} / ${alpha * (0.6 + 0.4 * mood.tail)})`);
      g.addColorStop(1, `rgb(${a.color} / ${alpha})`);
      ctx.fillStyle = g;
      ctx.fill();
      ctx.restore();
    }

    function draw() {
      ctx.clearRect(0, 0, w, h);
      for (const a of arrows) drawArrow(a);
    }

    function step(dt) {
      const margin = mood.len[1] * 1.8; // past the edge by more than the longest arrow
      for (let i = 0; i < arrows.length; i++) {
        const a = arrows[i];
        a.age += dt;
        a.angle += a.turn * dt;
        const dx = Math.cos(a.angle);
        const dy = Math.sin(a.angle);
        a.x += dx * a.speed * dt;
        a.y += dy * a.speed * dt;
        // gone past an edge it moves away from: a new one comes in, at the same depth
        if (
          (dy < 0 && a.y < -margin) ||
          (dy > 0 && a.y > h + margin) ||
          (dx < 0 && a.x < -margin) ||
          (dx > 0 && a.x > w + margin)
        ) {
          arrows[i] = spawn(false, a.depth);
        }
      }
    }

    function frame(now) {
      raf = requestAnimationFrame(frame);
      if (now - last < FRAME_MS) return;
      const dt = Math.min((now - last) / 1000, 0.1);
      last = now;
      step(dt);
      draw();
    }

    function start() {
      cancelAnimationFrame(raf);
      raf = 0;
      if (document.hidden || still.matches) return draw();
      last = performance.now();
      raf = requestAnimationFrame(frame);
    }

    resize();
    start();
    addEventListener('resize', resize);
    document.addEventListener('visibilitychange', start);
    still.addEventListener('change', start);
    return () => {
      cancelAnimationFrame(raf);
      removeEventListener('resize', resize);
      document.removeEventListener('visibilitychange', start);
      still.removeEventListener('change', start);
    };
  });
</script>

<canvas class="arrow-field" bind:this={canvas} aria-hidden="true"></canvas>

<style>
  .arrow-field {
    position: fixed;
    top: 0;
    left: 0;
    /* above the page background (body paints its own, over anything below 0),
       under the app (.shell and .center-screen sit at 1) */
    z-index: 0;
    pointer-events: none;
  }
</style>
