(() => {
  'use strict';
  document.documentElement.classList.add('js');

  const $ = (s, el = document) => el.querySelector(s);
  const $$ = (s, el = document) => [...el.querySelectorAll(s)];
  const reduced = window.matchMedia('(prefers-reduced-motion: reduce)').matches;

  // Nav border once the page scrolls.
  const nav = $('.nav');
  const onScroll = () => nav.classList.toggle('is-scrolled', window.scrollY > 8);
  onScroll();
  window.addEventListener('scroll', onScroll, { passive: true });

  // Segmented controls: move the thumb and report the choice.
  function initSeg(seg, onChange) {
    const buttons = $$('button', seg);
    seg.style.setProperty('--n', buttons.length);
    const select = (btn, fire = true) => {
      const idx = buttons.indexOf(btn);
      buttons.forEach((b, i) => {
        b.setAttribute('aria-selected', String(i === idx));
        b.tabIndex = i === idx ? 0 : -1;
      });
      seg.style.setProperty('--idx', idx);
      if (fire) onChange(btn, idx);
    };
    buttons.forEach((b) => b.addEventListener('click', () => select(b)));
    // Arrow keys move between tabs, as tablists should.
    seg.addEventListener('keydown', (e) => {
      if (e.key !== 'ArrowRight' && e.key !== 'ArrowLeft') return;
      const cur = buttons.findIndex((b) => b.getAttribute('aria-selected') === 'true');
      const next = buttons[(cur + (e.key === 'ArrowRight' ? 1 : -1) + buttons.length) % buttons.length];
      select(next);
      next.focus();
      e.preventDefault();
    });
    select(buttons.find((b) => b.getAttribute('aria-selected') === 'true') || buttons[0], false);
    return { select, buttons };
  }

  // Hero: Terminal / Desktop.
  const heroSeg = $('[data-seg="hero"]');
  if (heroSeg) {
    const title = $('.showcase .window-title');
    initSeg(heroSeg, (btn) => {
      const id = btn.dataset.target;
      $$('.showcase .shot').forEach((img) => img.classList.toggle('is-active', img.id === id));
      title.textContent = id === 'hero-gui' ? title.dataset.titleGui : title.dataset.titleTui;
    });
  }

  // Gallery: app x view.
  const captions = {
    home: "Home: what's due, what's running, and how your last two weeks went.",
    tasks: 'Tasks: overdue, today, upcoming and done, with every detail of the selected task beside them.',
    kanban: 'Kanban: drag cards (or press [ and ]) between To do, In progress and Done.',
  };
  const gallery = $('[data-gallery]');
  if (gallery) {
    const state = { app: 'tui', view: 'home' };
    const titleEl = $('[data-gallery-title]');
    const capEl = $('[data-gallery-caption]');
    const viewName = { home: 'Home', tasks: 'Work', kanban: 'Kanban board' };
    const render = () => {
      const key = `${state.app}-${state.view}`;
      $$('.shot', gallery).forEach((img) => img.classList.toggle('is-active', img.dataset.key === key));
      // Light desktop shots get a light backdrop so letterboxing never shows.
      gallery.toggleAttribute('data-light', key === 'gui-home' || key === 'gui-tasks');
      titleEl.textContent = state.app === 'tui' ? `tickbox, ${viewName[state.view]}` : `TickBox, ${viewName[state.view]}`;
      capEl.textContent = captions[state.view];
    };
    initSeg($('[data-seg="app"]'), (btn) => { state.app = btn.dataset.value; render(); });
    initSeg($('[data-seg="view"]'), (btn) => { state.view = btn.dataset.value; render(); });
  }

  // Download: pick the visitor's OS by default.
  const osSeg = $('[data-seg="os"]');
  if (osSeg) {
    const show = (os) => {
      $$('.dl-panel').forEach((p) => {
        const on = p.dataset.os === os;
        p.hidden = !on;
        p.classList.toggle('is-active', on);
      });
    };
    const ctl = initSeg(osSeg, (btn) => show(btn.dataset.value));
    const ua = (navigator.userAgentData && navigator.userAgentData.platform) || navigator.platform || navigator.userAgent || '';
    let os = 'mac';
    if (/win/i.test(ua)) os = 'windows';
    else if (/linux|x11|cros/i.test(ua) && !/android/i.test(navigator.userAgent)) os = 'linux';
    const btn = ctl.buttons.find((b) => b.dataset.value === os);
    ctl.select(btn, false);
    $$('.dl-panel').forEach((p) => { p.hidden = p.dataset.os !== os; p.classList.remove('is-active'); });
  }

  // Copy buttons. Every button gets the hero's icons.
  const idle = $('.copy-icon-idle svg');
  const done = $('.copy-icon-done svg');
  $$('.copy').forEach((btn) => {
    const i = $('.copy-icon-idle', btn);
    const d = $('.copy-icon-done', btn);
    if (!i.firstChild && idle) i.appendChild(idle.cloneNode(true));
    if (!d.firstChild && done) d.appendChild(done.cloneNode(true));
    let timer;
    btn.addEventListener('click', async () => {
      const text = btn.closest('[data-copy]').dataset.copy;
      try {
        await navigator.clipboard.writeText(text);
      } catch {
        const ta = document.createElement('textarea');
        ta.value = text; ta.style.position = 'fixed'; ta.style.opacity = '0';
        document.body.appendChild(ta); ta.select();
        try { document.execCommand('copy'); } catch {}
        ta.remove();
      }
      btn.classList.add('is-copied');
      btn.setAttribute('aria-label', 'Copied');
      clearTimeout(timer);
      timer = setTimeout(() => { btn.classList.remove('is-copied'); btn.setAttribute('aria-label', 'Copy'); }, 1600);
    });
  });

  // Agent log: lines arrive one by one the first time it scrolls into view.
  const term = $('.term-body');
  if (term && !reduced) {
    const parts = term.innerHTML.split('\n');
    term.innerHTML = parts.map((l) => `<span class="line">${l}</span>`).join('\n');
    const lines = $$('.line', term);
    const io = new IntersectionObserver((entries) => {
      if (!entries.some((e) => e.isIntersecting)) return;
      io.disconnect();
      lines.forEach((l, i) => setTimeout(() => l.classList.add('is-in'), 200 + i * (i === lines.length - 1 ? 260 : 220)));
    }, { threshold: 0.4 });
    io.observe(term);
  }

  // Scroll reveal, once. Siblings in a grid get a short stagger.
  const reveals = $$('.reveal');
  if ('IntersectionObserver' in window) {
    const groups = new Map();
    reveals.forEach((el) => {
      const parent = el.parentElement;
      const n = groups.get(parent) || 0;
      groups.set(parent, n + 1);
      if (n) el.style.setProperty('--d', `${Math.min(n, 5) * 50}ms`);
    });
    const io = new IntersectionObserver((entries) => {
      entries.forEach((e) => {
        if (e.isIntersecting) { e.target.classList.add('is-in'); io.unobserve(e.target); }
      });
    }, { rootMargin: '0px 0px -10% 0px', threshold: 0.08 });
    reveals.forEach((el) => io.observe(el));
  } else {
    reveals.forEach((el) => el.classList.add('is-in'));
  }

  // Show the latest version in the hero pill.
  const v = $('[data-version]');
  if (v) {
    fetch('https://api.github.com/repos/fadyelgendy/tickbox/releases/latest', { headers: { Accept: 'application/vnd.github+json' } })
      .then((r) => (r.ok ? r.json() : null))
      .then((j) => { if (j && j.tag_name) v.textContent = `${j.tag_name} is out`; })
      .catch(() => {});
  }
})();
