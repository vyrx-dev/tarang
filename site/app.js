(() => {
  "use strict";

  const REPO_URL = "https://github.com/vyrx-dev/tarang";
  const CATEGORY_ORDER = [
    "Light & Sweeps",
    "Motion & Geometry",
    "Retro & Text",
    "Particles & Physics",
    "Organic & Weather",
    "Sci-Fi & Cosmic",
  ];

  const DOC_PAGES = [
    { slug: "overview", title: "Overview", repoPath: "README.md" },
    { slug: "getting-started", title: "Getting started", repoPath: "docs/GETTING-STARTED.md", group: "Guide" },
    { slug: "configuration", title: "Configuration", repoPath: "docs/CONFIGURATION.md", group: "Guide" },
    { slug: "styling-and-timing", title: "Styling and timing", repoPath: "docs/STYLING-AND-TIMING.md", group: "Guide" },
    { slug: "integration", title: "Host integration", repoPath: "docs/INTEGRATION.md", group: "Guide" },
    { slug: "examples", title: "Recipes", repoPath: "docs/EXAMPLES.md", group: "Guide" },
    { slug: "troubleshooting", title: "Troubleshooting", repoPath: "docs/TROUBLESHOOTING.md", group: "Guide" },
    { slug: "effects", title: "Effects catalog", repoPath: "docs/EFFECTS.md", group: "Reference" },
    { slug: "api", title: "API reference", repoPath: "docs/API.md", group: "Reference" },
    { slug: "architecture", title: "Architecture", repoPath: "docs/ARCHITECTURE.md", group: "Internals" },
    { slug: "performance", title: "Performance budgets", repoPath: "docs/PERF-BUDGETS.md", group: "Internals" },
  ].map((page) => ({
    ...page,
    file: `content/${page.repoPath.split("/").pop()}`,
  }));
  const DOC_LINK_MAP = Object.fromEntries(DOC_PAGES.map(({ repoPath, slug }) => [
    repoPath.toLowerCase(), slug,
  ]));
  const DOC_HEADING_ALIASES = {
    "overview/why-tarang": "getting-started",
    "overview/effects": "effects",
    "overview/hosts-and-accessibility": "integration",
    "overview/performance": "performance",
    "overview/faq": "troubleshooting",
    "api/quick-start-standalone-9-lines": "overview/quick-start",
    "api/quick-start-bubble-tea-v2-10-lines": "integration/embed-an-animated-status-line",
    "api/core-options-tarangnew": "configuration",
    "api/composition": "examples/chain-and-replay-effects",
    "api/built-in-effects-githubcomvyrx-devtarangeffects": "effects",
    "api/effect-registry": "effects/registry-and-composition",
    "api/bubble-tea-v2-adapter-options-adaptersbubbletea": "integration/adapter-options",
    "architecture/1-package-tree-and-dependency-rules": "architecture/packages-and-dependencies",
    "architecture/2-core-types-and-signatures": "api",
    "architecture/21-color-gradient-and-style-colorgo-stylego": "api/color-gradient-and-style",
    "architecture/22-target-parsing-targetgo": "api/target-glyph-and-frame",
    "architecture/23-frame-buffer-and-sgr-emission-framego": "architecture/cell-grid-and-ansi-encoding",
    "architecture/24-effect-interface-and-combinators-effectgo": "api/effects-and-composition",
    "architecture/25-player-and-options-playergo-envgo": "api/player-and-options",
    "architecture/26-easing-easeeasego-and-effects-effectsgo": "api/ease",
    "architecture/27-bubble-tea-v2-adapter-adaptersbubbleteamodelgo": "api/bubble-tea-v2-adapter",
    "architecture/3-per-frame-data-flow": "architecture/per-frame-data-flow",
    "architecture/4-lifecycle-state-machine": "configuration/resize-and-replay",
    "architecture/5-buffer-ownership-concurrency-and-errors": "architecture/ownership-and-lifecycle",
    "architecture/6-degradation-behavior": "configuration/respect-terminal-preferences",
    "architecture/7-how-to-add-a-new-effect": "architecture/add-a-built-in-effect",
    "performance/measured-effect-baselines-t10": "performance/reference-hardware-baseline",
  };

  const reducedMotion = window.matchMedia("(prefers-reduced-motion: reduce)").matches;
  const saveData = Boolean(navigator.connection && navigator.connection.saveData);
  const skipAutoPlay = reducedMotion || saveData;

  const SCROLL_SPY_KEYS = new Set([
    "ArrowDown",
    "ArrowUp",
    "End",
    "Home",
    "PageDown",
    "PageUp",
    " ",
    "Spacebar",
  ]);

  // Sidebar jumps scroll programmatically. Lock the scroll spy until that scroll
  // settles so intermediate cards and headings do not flash through the highlight.
  const scrollSpyLock = (() => {
    let locked = false;
    let timer = 0;

    const release = () => {
      locked = false;
      clearTimeout(timer);
      timer = 0;
    };

    const releaseOnManualScroll = (event) => {
      if (event.type === "keydown") {
        const el = event.target;
        if (
          el &&
          (el.tagName === "INPUT" || el.tagName === "TEXTAREA" || el.isContentEditable)
        ) {
          return;
        }
        if (!SCROLL_SPY_KEYS.has(event.key)) return;
      }
      release();
    };

    const releaseOnPageScrollEnd = (event) => {
      if (event.target === document) release();
    };

    document.addEventListener("scrollend", releaseOnPageScrollEnd, { passive: true });
    window.addEventListener("wheel", releaseOnManualScroll, { passive: true });
    window.addEventListener("touchstart", releaseOnManualScroll, { passive: true });
    window.addEventListener("pointerdown", releaseOnManualScroll, { passive: true });
    document.addEventListener("keydown", releaseOnManualScroll);

    return {
      lock(delay = 900) {
        locked = true;
        clearTimeout(timer);
        timer = setTimeout(release, delay);
      },
      release,
      get locked() {
        return locked;
      },
    };
  })();

  const state = {
    section: "showcase",
    docSlug: "overview",
    allEffects: [],
    readyEffects: [],
    category: "All",
    query: "",
    // name -> { card, playerEl, fx, player, inView }
    cards: new Map(),
    cardObserver: null,
    zoomIndex: -1,
    zoomPlayer: null,
    tocObserver: null,
    docCache: new Map(),
    docLoaded: null,
  };

  // ── DOM refs ────────────────────────────────────────────────────────────

  const viewShowcase = document.getElementById("view-showcase");
  const viewDocs = document.getElementById("view-docs");
  const sectionTabs = document.querySelectorAll(".section-tab");

  const mobileLayout = window.matchMedia("(max-width: 880px)");
  const filterToggle = document.getElementById("filter-toggle");
  const searchInput = document.getElementById("effect-search");
  const categoryChips = document.getElementById("category-chips");
  const effectGrid = document.getElementById("effect-grid");
  const emptyState = document.getElementById("empty-state");
  const effectsSidebar = document.getElementById("effects-sidebar");
  const effectsNav = document.getElementById("effects-nav");
  const wipSection = document.getElementById("wip-section");
  const wipNote = document.getElementById("wip-note");
  const wipList = document.getElementById("wip-list");

  const zoomDialog = document.getElementById("zoom-dialog");
  const zoomPlayerEl = document.getElementById("zoom-player");
  const zoomTitle = document.getElementById("zoom-title");
  const zoomPrev = document.getElementById("zoom-prev");
  const zoomNext = document.getElementById("zoom-next");
  const zoomReplay = document.getElementById("zoom-replay");
  const zoomCopy = document.getElementById("zoom-copy");
  const zoomClose = document.getElementById("zoom-close");

  const docsMenu = document.getElementById("docs-menu");
  const docsMobilePage = document.getElementById("docs-mobile-page");
  const docsDrawer = document.getElementById("docs-drawer");
  const docsSidebar = document.getElementById("docs-sidebar");
  const docsArticle = viewDocs.querySelector(".docs-article");
  const docsNav = document.getElementById("docs-nav");
  const docsContent = document.getElementById("docs-content");
  const docsPager = document.getElementById("docs-pager");
  const docsEditLink = document.getElementById("docs-edit-link");
  const docsToc = document.getElementById("docs-toc");
  const docsTocList = document.getElementById("docs-toc-list");

  const themeToggle = document.getElementById("theme-toggle");
  const metaThemeColor = document.getElementById("meta-theme-color");
  const brandHome = document.getElementById("brand-home");

  const sponsorOpen = document.getElementById("sponsor-open");
  const showcaseSupport = document.getElementById("showcase-support");
  const showcaseSponsorOpen = document.getElementById("showcase-sponsor-open");
  const sponsorDialog = document.getElementById("sponsor-dialog");
  const sponsorClose = document.getElementById("sponsor-close");
  const sponsorModalLinks = document.getElementById("sponsor-modal-links");

  // ── Clipboard Helper ────────────────────────────────────────────────────

  async function copyText(text, btn) {
    try {
      await navigator.clipboard.writeText(text);
    } catch {
      const ta = document.createElement("textarea");
      ta.value = text;
      ta.style.position = "fixed";
      ta.style.opacity = "0";
      document.body.appendChild(ta);
      ta.select();
      document.execCommand("copy");
      ta.remove();
    }
    if (!btn) return;

    const iconButton = btn.classList.contains("icon-copy");
    btn.classList.add("is-copied");
    clearTimeout(btn._copyTimer);

    if (iconButton) {
      btn._copyTimer = setTimeout(() => {
        btn.classList.remove("is-copied");
      }, 1400);
      return;
    }

    if (btn._originalText === undefined) {
      btn._originalText = btn.textContent;
    }
    const original = btn._originalText;
    const lowercase = /^[a-z]/.test(original.trim());
    btn.textContent = lowercase ? "copied" : "Copied";
    btn._copyTimer = setTimeout(() => {
      btn.textContent = original;
      btn.classList.remove("is-copied");
    }, 1400);
  }

  document.addEventListener("click", (e) => {
    const btn = e.target.closest("[data-copy]");
    if (!btn) return;
    copyText(btn.getAttribute("data-copy"), btn);
  });

  // ── Theme Toggle ────────────────────────────────────────────────────────

  function applyTheme(theme) {
    document.documentElement.dataset.theme = theme;
    if (metaThemeColor) {
      metaThemeColor.setAttribute("content", theme === "light" ? "#fafafa" : "#0c0c0e");
    }
    if (themeToggle) {
      themeToggle.setAttribute(
        "aria-label",
        theme === "light" ? "Switch to dark theme" : "Switch to light theme"
      );
    }
    try {
      localStorage.setItem("tarang-theme", theme);
    } catch {
      // ignore storage failures
    }
  }

  function initTheme() {
    if (!themeToggle) return;
    const current = document.documentElement.dataset.theme || "dark";
    themeToggle.setAttribute(
      "aria-label",
      current === "light" ? "Switch to dark theme" : "Switch to light theme"
    );
    themeToggle.addEventListener("click", () => {
      const next = document.documentElement.dataset.theme === "light" ? "dark" : "light";
      applyTheme(next);
    });
  }

  // ── Brand ───────────────────────────────────────────────────────────────

  brandHome.addEventListener("click", (e) => {
    if (e.button !== 0 || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return;
    if (window.location.href !== brandHome.href) return;
    e.preventDefault();
    window.location.reload();
  });

  // ── Funding / Sponsorship UI ────────────────────────────────────────────

  function initFunding() {
    const entries = (window.TARANG_FUNDING || []).filter(
      (item) => item && typeof item.url === "string" && /^https:\/\//.test(item.url.trim())
    );
    if (entries.length === 0) return;

    if (sponsorOpen) sponsorOpen.hidden = false;
    if (showcaseSupport) showcaseSupport.hidden = false;

    const openDialog = () => {
      if (sponsorDialog && typeof sponsorDialog.showModal === "function") {
        sponsorDialog.showModal();
      } else {
        window.open(entries[0].url, "_blank", "noopener");
      }
    };

    if (sponsorOpen) sponsorOpen.addEventListener("click", openDialog);
    if (showcaseSponsorOpen) showcaseSponsorOpen.addEventListener("click", openDialog);
    if (sponsorClose) sponsorClose.addEventListener("click", () => sponsorDialog.close());
    if (sponsorDialog) {
      sponsorDialog.addEventListener("click", (e) => {
        if (e.target === sponsorDialog) sponsorDialog.close();
      });
    }

    if (sponsorModalLinks) {
      sponsorModalLinks.replaceChildren(
        ...entries.map((item) => {
          const a = document.createElement("a");
          a.href = item.url;
          a.target = "_blank";
          a.rel = "noopener";
          a.className = "sponsor-item";

          const ns = "http://www.w3.org/2000/svg";
          const icon = document.createElementNS(ns, "svg");
          icon.setAttribute("viewBox", "0 0 24 24");
          icon.setAttribute("aria-hidden", "true");
          const path = document.createElementNS(ns, "path");
          path.setAttribute("d", item.iconPath);
          icon.append(path);

          const arrow = document.createElement("span");
          arrow.className = "sponsor-item-arrow";
          arrow.setAttribute("aria-hidden", "true");
          arrow.textContent = "↗";

          a.append(icon, item.label, arrow);
          return a;
        })
      );
    }
  }

  // ── Canvas Player Helpers ───────────────────────────────────────────────

  function safePause(player) {
    if (!player) return;
    try {
      player.pause();
    } catch {
      // ignore
    }
  }

  function safePlay(player) {
    if (!player) return;
    try {
      player.play();
    } catch {
      // ignore
    }
  }

  function safeDispose(player) {
    if (!player) return;
    safePause(player);
    try {
      player.dispose();
    } catch {
      // ignore
    }
  }

  function createPlayer(container, effect, opts) {
    if (!window.TarangPlayer || typeof window.TarangPlayer.create !== "function") {
      container.innerHTML = '<div class="terminal-skeleton">Player unavailable</div>';
      return null;
    }
    container.replaceChildren();
    return window.TarangPlayer.create(container, effect.cast, {
      cols: effect.width || 76,
      rows: effect.height || 24,
      loop: true,
      autoPlay: !skipAutoPlay,
      posterFinal: skipAutoPlay,
      ...opts,
    });
  }

  // ── Multi-Card Gallery with Viewport-Aware Playback ─────────────────────

  function canGridPlay() {
    return (
      state.section === "showcase" &&
      !document.hidden &&
      !(zoomDialog && zoomDialog.open)
    );
  }

  function syncCardPlayback(rec) {
    if (!rec) return;
    const active = canGridPlay() && rec.inView && !rec.card.hidden;
    if (active) {
      if (!rec.player) {
        rec.player = createPlayer(rec.playerEl, rec.fx);
      } else if (!skipAutoPlay) {
        safePlay(rec.player);
      }
    } else if (rec.player) {
      safePause(rec.player);
    }
  }

  function pauseAllGridPlayers() {
    for (const rec of state.cards.values()) {
      safePause(rec.player);
    }
  }

  function syncAllGridPlayers() {
    for (const rec of state.cards.values()) {
      syncCardPlayback(rec);
    }
  }

  document.addEventListener("visibilitychange", () => {
    if (document.hidden) {
      pauseAllGridPlayers();
      safePause(state.zoomPlayer);
    } else {
      if (zoomDialog && zoomDialog.open) {
        if (!skipAutoPlay) safePlay(state.zoomPlayer);
      } else {
        syncAllGridPlayers();
      }
    }
  });

  function createZoomIcon() {
    const ns = "http://www.w3.org/2000/svg";
    const svg = document.createElementNS(ns, "svg");
    svg.setAttribute("width", "13");
    svg.setAttribute("height", "13");
    svg.setAttribute("viewBox", "0 0 16 16");
    svg.setAttribute("fill", "none");
    svg.setAttribute("stroke", "currentColor");
    svg.setAttribute("stroke-width", "1.5");
    svg.setAttribute("stroke-linecap", "round");
    svg.setAttribute("stroke-linejoin", "round");
    svg.setAttribute("aria-hidden", "true");
    const path = document.createElementNS(ns, "path");
    path.setAttribute("d", "M10 2h4v4M14 2l-4.5 4.5M6 14H2v-4M2 14l4.5-4.5");
    svg.append(path);
    return svg;
  }

  function renderGallery() {
    if (!effectGrid) return;

    if (state.cardObserver) {
      state.cardObserver.disconnect();
      state.cardObserver = null;
    }
    for (const rec of state.cards.values()) {
      safeDispose(rec.player);
    }
    state.cards.clear();

    const fragment = document.createDocumentFragment();

    state.readyEffects.forEach((fx, idx) => {
      const card = document.createElement("article");
      card.className = "fx-card";
      card.dataset.name = fx.name;
      card.tabIndex = -1;
      card.setAttribute("aria-label", fx.title);

      const screen = document.createElement("div");
      screen.className = "card-screen";

      const playerEl = document.createElement("div");
      playerEl.className = "card-player";

      const zoomBtn = document.createElement("button");
      zoomBtn.type = "button";
      zoomBtn.className = "card-zoom";
      zoomBtn.setAttribute("aria-label", `Zoom ${fx.title}`);
      zoomBtn.title = "Zoom";
      zoomBtn.append(createZoomIcon());
      zoomBtn.addEventListener("click", () => openZoom(idx));

      screen.append(playerEl);

      const bar = document.createElement("div");
      bar.className = "card-bar";

      const name = document.createElement("span");
      name.className = "card-name";
      name.textContent = fx.title;

      const actions = document.createElement("div");
      actions.className = "card-actions";

      const replayBtn = document.createElement("button");
      replayBtn.type = "button";
      replayBtn.className = "card-btn";
      replayBtn.textContent = "replay";
      replayBtn.title = `Replay ${fx.title}`;
      replayBtn.addEventListener("click", () => {
        const rec = state.cards.get(fx.name);
        if (!rec) return;
        if (!rec.player) {
          rec.player = createPlayer(rec.playerEl, fx, { autoPlay: true });
          return;
        }
        try {
          rec.player.seek(0);
          rec.player.play();
        } catch {
          rec.player = createPlayer(rec.playerEl, fx, { autoPlay: true });
        }
      });

      const copyBtn = document.createElement("button");
      copyBtn.type = "button";
      copyBtn.className = "card-btn";
      copyBtn.textContent = "copy";
      copyBtn.title = `Copy ${fx.snippet}`;
      copyBtn.setAttribute("data-copy", fx.snippet);

      actions.append(replayBtn, copyBtn, zoomBtn);
      bar.append(name, actions);
      card.append(screen, bar);
      fragment.append(card);

      state.cards.set(fx.name, {
        card,
        playerEl,
        fx,
        player: null,
        inView: !("IntersectionObserver" in window),
      });
    });

    effectGrid.replaceChildren(fragment);
    observeCards();
  }

  function observeCards() {
    state.cardObserver?.disconnect();
    if ("IntersectionObserver" in window) {
      state.cardObserver = new IntersectionObserver(
        (entries) => {
          for (const entry of entries) {
            const rec = state.cards.get(entry.target.dataset.name);
            if (!rec) continue;
            rec.inView = entry.isIntersecting;
            syncCardPlayback(rec);
          }
        },
        { rootMargin: mobileLayout.matches ? "0px" : "120px 0px", threshold: 0.01 }
      );
      for (const rec of state.cards.values()) {
        state.cardObserver.observe(rec.card);
      }
    } else {
      syncAllGridPlayers();
    }
  }

  // ── Showcase Sidebar ────────────────────────────────────────────────────

  function renderEffectsNav() {
    const records = [...state.cards.values()].filter((rec) => rec.fx.ready);
    const ordered = records.slice().sort((a, b) => a.fx.title.localeCompare(b.fx.title));
    let preferred;

    const setCurrent = (rec) => {
      const active = effectsNav.querySelector('[aria-current="location"]');
      const next = rec?.navItem.firstElementChild;
      if (active === next) return;
      active?.removeAttribute("aria-current");
      if (!next) return;
      next.setAttribute("aria-current", "location");

      // Keep the current effect visible inside the sidebar without moving the page.
      const item = next.getBoundingClientRect();
      const nav = effectsNav.getBoundingClientRect();
      if (item.top < nav.top) effectsNav.scrollTop += item.top - nav.top;
      if (item.bottom > nav.bottom) effectsNav.scrollTop += item.bottom - nav.bottom;
    };

    effectsNav.replaceChildren(...ordered.map((rec) => {
      const item = document.createElement("li");
      const button = document.createElement("button");
      button.type = "button";
      button.textContent = rec.fx.title;
      button.addEventListener("click", () => {
        scrollSpyLock.lock();
        preferred = rec;
        setCurrent(rec);
        rec.card.focus({ preventScroll: true });
        rec.card.scrollIntoView({ block: "start" });
      });
      item.append(button);
      rec.navItem = item;
      return item;
    }));

    if (!("IntersectionObserver" in window)) return;
    const visible = new Set();
    const observer = new IntersectionObserver((entries) => {
      for (const entry of entries) {
        if (entry.isIntersecting) visible.add(entry.target);
        else visible.delete(entry.target);
      }
      if (scrollSpyLock.locked) return;
      // A jump can land beside another card or stop at the end of the page.
      if (preferred && !preferred.card.hidden && visible.has(preferred.card)) {
        setCurrent(preferred);
      } else {
        setCurrent(records.find(({ card }) => !card.hidden && visible.has(card)));
      }
    }, { rootMargin: "-80px 0px -30% 0px", threshold: 0 });
    records.forEach(({ card }) => observer.observe(card));
  }

  // ── Zoom Lightbox ───────────────────────────────────────────────────────

  function renderZoomAt(index) {
    if (!state.readyEffects.length || !zoomPlayerEl) return;
    const n = state.readyEffects.length;
    state.zoomIndex = ((index % n) + n) % n;
    const fx = state.readyEffects[state.zoomIndex];

    if (zoomTitle) zoomTitle.textContent = fx.title;
    if (zoomCopy) zoomCopy.setAttribute("data-copy", fx.snippet);

    safeDispose(state.zoomPlayer);
    state.zoomPlayer = createPlayer(zoomPlayerEl, fx, { autoPlay: !skipAutoPlay });
  }

  function openZoom(index) {
    if (!zoomDialog || !state.readyEffects.length) return;
    pauseAllGridPlayers();
    if (!zoomDialog.open && typeof zoomDialog.showModal === "function") {
      zoomDialog.showModal();
    }
    renderZoomAt(index);
  }

  function closeZoom() {
    safeDispose(state.zoomPlayer);
    state.zoomPlayer = null;
    state.zoomIndex = -1;
    if (zoomDialog && zoomDialog.open) {
      zoomDialog.close();
    }
    syncAllGridPlayers();
  }

  if (zoomPrev) zoomPrev.addEventListener("click", () => renderZoomAt(state.zoomIndex - 1));
  if (zoomNext) zoomNext.addEventListener("click", () => renderZoomAt(state.zoomIndex + 1));
  if (zoomReplay) {
    zoomReplay.addEventListener("click", () => {
      if (!state.zoomPlayer) {
        renderZoomAt(state.zoomIndex);
        return;
      }
      try {
        state.zoomPlayer.seek(0);
        state.zoomPlayer.play();
      } catch {
        renderZoomAt(state.zoomIndex);
      }
    });
  }
  if (zoomClose) zoomClose.addEventListener("click", closeZoom);
  if (zoomDialog) {
    zoomDialog.addEventListener("click", (e) => {
      if (e.target === zoomDialog) closeZoom();
    });
    zoomDialog.addEventListener("close", () => {
      safeDispose(state.zoomPlayer);
      state.zoomPlayer = null;
      state.zoomIndex = -1;
      syncAllGridPlayers();
    });
  }

  // ── Category Chips & Filter ─────────────────────────────────────────────

  function effectMatches(fx, query) {
    if (!query) return true;
    return (
      fx.name.toLowerCase().includes(query) ||
      fx.title.toLowerCase().includes(query) ||
      fx.category.toLowerCase().includes(query)
    );
  }

  function orderedCategories(effects) {
    const present = new Set(effects.map((fx) => fx.category));
    const ordered = CATEGORY_ORDER.filter((cat) => present.has(cat));
    for (const cat of present) {
      if (!CATEGORY_ORDER.includes(cat)) ordered.push(cat);
    }
    return ordered;
  }

  function setFiltersOpen(open) {
    filterToggle.setAttribute("aria-expanded", String(open));
    if (open) categoryChips.querySelector(".is-active")?.focus();
  }

  filterToggle.addEventListener("click", () => {
    setFiltersOpen(filterToggle.getAttribute("aria-expanded") === "false");
  });

  document.addEventListener("click", (e) => {
    if (filterToggle.getAttribute("aria-expanded") === "true" && !filterToggle.parentElement.contains(e.target)) {
      setFiltersOpen(false);
    }
  });

  function renderCategoryChips() {
    if (!categoryChips) return;
    const counts = new Map();
    for (const fx of state.readyEffects) {
      counts.set(fx.category, (counts.get(fx.category) || 0) + 1);
    }
    const categories = ["All", ...orderedCategories(state.readyEffects)];
    const chips = categories.map((cat) => {
      const btn = document.createElement("button");
      btn.type = "button";
      btn.className = "cat-chip" + (state.category === cat ? " is-active" : "");
      btn.setAttribute("aria-pressed", String(state.category === cat));
      btn.textContent = cat;
      const count = document.createElement("span");
      count.className = "cat-chip-count";
      count.textContent = String(cat === "All" ? state.readyEffects.length : counts.get(cat) || 0);
      btn.append(count);
      btn.addEventListener("click", () => {
        state.category = cat;
        const active = categoryChips.querySelector(".is-active");
        active.classList.remove("is-active");
        active.setAttribute("aria-pressed", "false");
        btn.classList.add("is-active");
        btn.setAttribute("aria-pressed", "true");
        filterToggle.classList.toggle("is-active", cat !== "All");
        filterToggle.setAttribute("aria-label", cat === "All" ? "Filters" : `Filters, active category: ${cat}`);
        if (mobileLayout.matches) {
          setFiltersOpen(false);
          filterToggle.focus();
        }
        applyFilters();
      });
      return btn;
    });
    categoryChips.replaceChildren(...chips);
    filterToggle.disabled = false;
  }

  function applyFilters() {
    const query = state.query.trim().toLowerCase();
    let visibleCount = 0;

    for (const rec of state.cards.values()) {
      const catMatch = state.category === "All" || rec.fx.category === state.category;
      const qMatch = effectMatches(rec.fx, query);
      const show = catMatch && qMatch;
      rec.card.hidden = !show;
      if (rec.navItem) {
        rec.navItem.hidden = !show;
        if (!show) rec.navItem.firstElementChild.removeAttribute("aria-current");
      }
      if (show) visibleCount += 1;
      syncCardPlayback(rec);
    }

    if (emptyState) emptyState.hidden = visibleCount > 0;
    effectsSidebar.hidden = !effectsNav.querySelector("li:not([hidden])");
  }

  if (searchInput) {
    searchInput.addEventListener("input", () => {
      state.query = searchInput.value;
      applyFilters();
    });
  }

  // ── Work-in-progress effects ────────────────────────────────────────────

  function renderWip() {
    if (!wipSection || !wipList) return;
    const wip = state.allEffects.filter((fx) => !fx.ready);
    if (wip.length === 0) {
      wipSection.hidden = true;
      wipList.replaceChildren();
      return;
    }

    if (wipNote) {
      wipNote.textContent = `${wip.length} effects being tuned to match originals`;
    }
    wipList.replaceChildren(
      ...wip.map((fx) => {
        const span = document.createElement("span");
        span.className = "wip-item";
        span.textContent = fx.title;
        return span;
      })
    );
    wipSection.hidden = false;
  }

  // ── Docs Section ────────────────────────────────────────────────────────

  function syncMobileLayout() {
    searchInput.placeholder = mobileLayout.matches ? "Search effects" : "Filter";
    if (mobileLayout.matches) {
      docsDrawer.firstElementChild.append(docsSidebar);
    } else {
      if (docsDrawer.open) docsDrawer.close();
      docsArticle.before(docsSidebar);
      setFiltersOpen(false);
    }
  }

  mobileLayout.addEventListener("change", () => {
    syncMobileLayout();
    if (state.cards.size) observeCards();
  });

  docsMenu.addEventListener("click", () => docsDrawer.showModal());
  document.getElementById("docs-drawer-close").addEventListener("click", () => docsDrawer.close());
  docsDrawer.addEventListener("click", (e) => {
    if (e.target === docsDrawer || e.target.closest("a[href]")) docsDrawer.close();
  });

  function renderDocsNav() {
    const items = [];
    let group;
    for (const page of DOC_PAGES) {
      if (page.group && page.group !== group) {
        group = page.group;
        const heading = document.createElement("li");
        heading.className = "docs-nav-group";
        heading.textContent = group;
        items.push(heading);
      }
      const item = document.createElement("li");
      const link = document.createElement("a");
      link.href = `#docs/${page.slug}`;
      link.textContent = page.title;
      if (page.slug === state.docSlug) {
        link.className = "is-active";
        link.setAttribute("aria-current", "page");
        docsMobilePage.textContent = page.title;
      }
      item.append(link);
      items.push(item);
    }
    docsNav.replaceChildren(...items);
  }

  function renderDocsPager(currentSlug) {
    if (!docsPager) return;
    const idx = DOC_PAGES.findIndex((p) => p.slug === currentSlug);
    if (idx < 0) {
      docsPager.hidden = true;
      return;
    }
    const prev = idx > 0 ? DOC_PAGES[idx - 1] : null;
    const next = idx + 1 < DOC_PAGES.length ? DOC_PAGES[idx + 1] : null;
    const nodes = [];

    if (prev) {
      const a = document.createElement("a");
      a.className = "pager-link is-prev";
      a.href = `#docs/${prev.slug}`;
      const label = document.createElement("span");
      label.className = "pager-label";
      label.textContent = "← Previous";
      const title = document.createElement("span");
      title.className = "pager-title";
      title.textContent = prev.title;
      a.append(label, title);
      nodes.push(a);
    }
    if (next) {
      const a = document.createElement("a");
      a.className = "pager-link is-next";
      a.href = `#docs/${next.slug}`;
      const label = document.createElement("span");
      label.className = "pager-label";
      label.textContent = "Next →";
      const title = document.createElement("span");
      title.className = "pager-title";
      title.textContent = next.title;
      a.append(label, title);
      nodes.push(a);
    }

    docsPager.replaceChildren(...nodes);
    docsPager.hidden = nodes.length === 0;
  }

  function slugify(text) {
    return String(text || "")
      .toLowerCase()
      .replace(/[^\w\s-]/g, "")
      .trim()
      .replace(/\s+/g, "-")
      .replace(/-+/g, "-")
      .replace(/^-+|-+$/g, "");
  }

  function scrollToHeading(id) {
    if (!id) return;
    let key = id;
    try {
      key = decodeURIComponent(id);
    } catch {
      key = id;
    }
    const target = document.getElementById(key);
    if (!target) return;
    target.scrollIntoView({
      behavior: reducedMotion ? "auto" : "smooth",
      block: "start",
    });
  }

  function navigateToHeading(slug, id) {
    if (!slug || !id) return;
    const next = `#docs/${slug}/${encodeURIComponent(id)}`;
    if (window.location.hash === next) {
      scrollToHeading(id);
      return;
    }
    window.location.hash = next;
  }

  function buildToc(root, page) {
    if (!docsToc || !docsTocList) return;

    if (state.tocObserver) {
      state.tocObserver.disconnect();
      state.tocObserver = null;
    }
    docsTocList.replaceChildren();

    const headings = Array.from(root.querySelectorAll("h2, h3"));
    if (headings.length < 2) {
      docsToc.hidden = true;
      return;
    }

    const used = new Set();
    const links = [];
    const fragment = document.createDocumentFragment();

    const setCurrent = (activeLink) => {
      for (const link of links) {
        const active = link === activeLink;
        link.classList.toggle("is-active", active);
        if (active) link.setAttribute("aria-current", "location");
        else link.removeAttribute("aria-current");
      }
    };

    const activate = (link) => {
      scrollSpyLock.lock();
      setCurrent(link);
    };

    const activateById = (id) => {
      activate(links.find((link) => link.dataset.target === id));
    };

    for (const heading of headings) {
      const titleText = heading.textContent.trim();
      const base = slugify(titleText) || "section";
      let id = base;
      let suffix = 2;
      while (used.has(id)) {
        id = `${base}-${suffix}`;
        suffix += 1;
      }
      used.add(id);
      heading.id = id;

      // Add a subtle anchor link inside each heading that updates the shareable route.
      const anchor = document.createElement("a");
      anchor.className = "heading-anchor";
      anchor.href = `#docs/${page.slug}/${encodeURIComponent(id)}`;
      anchor.textContent = "#";
      anchor.setAttribute("aria-label", `Jump to ${titleText}`);
      anchor.addEventListener("click", (e) => {
        e.preventDefault();
        activateById(id);
        navigateToHeading(page.slug, id);
      });
      heading.append(anchor);

      const li = document.createElement("li");
      const a = document.createElement("a");
      a.href = `#docs/${page.slug}/${encodeURIComponent(id)}`;
      a.textContent = titleText;
      a.dataset.target = id;
      if (heading.tagName === "H3") a.classList.add("toc-h3");
      a.addEventListener("click", (e) => {
        e.preventDefault();
        activate(a);
        navigateToHeading(page.slug, id);
      });
      li.append(a);
      fragment.append(li);
      links.push(a);
    }

    docsTocList.append(fragment);
    docsToc.hidden = false;

    if (!("IntersectionObserver" in window)) return;

    const visible = new Set();
    state.tocObserver = new IntersectionObserver(
      (entries) => {
        for (const entry of entries) {
          if (entry.isIntersecting) visible.add(entry.target.id);
          else visible.delete(entry.target.id);
        }
        if (scrollSpyLock.locked) return;
        let activeId = null;
        for (const heading of headings) {
          if (visible.has(heading.id)) {
            activeId = heading.id;
            break;
          }
        }
        if (!activeId) return;
        setCurrent(links.find((link) => link.dataset.target === activeId));
      },
      { rootMargin: "-88px 0px -68% 0px", threshold: 0 }
    );
    headings.forEach((heading) => state.tocObserver.observe(heading));
  }

  function enhanceDocDOM(root, page) {
    root.querySelectorAll("img").forEach((img) => {
      const src = img.getAttribute("src") || "";
      if (src.endsWith("banner.svg")) {
        img.setAttribute("src", "banner.svg");
      }
    });

    root.querySelectorAll("a[href]").forEach((a) => {
      const href = a.getAttribute("href") || "";
      if (!href || href.startsWith("#docs/")) return;
      if (href.startsWith("#")) {
        a.setAttribute("href", `#docs/${page.slug}/${href.slice(1)}`);
        return;
      }

      if (!/^(?:[a-z][a-z\d+.-]*:|\/\/)/i.test(href)) {
        const repoBase = `${REPO_URL}/blob/main/`;
        const resolved = new URL(href, repoBase + page.repoPath);
        const repoPath = resolved.href.slice(repoBase.length).split(/[?#]/)[0];
        const mapped = DOC_LINK_MAP[repoPath.toLowerCase()];
        if (mapped) {
          const heading = resolved.hash ? `/${resolved.hash.slice(1)}` : "";
          a.setAttribute("href", `#docs/${mapped}${heading}`);
          return;
        }
        if (repoPath === "llms.txt") {
          a.setAttribute("href", "llms.txt");
        } else {
          const repoURL = repoPath.endsWith("/")
            ? resolved.href.replace("/blob/main/", "/tree/main/")
            : resolved.href;
          a.setAttribute("href", repoURL);
        }
      } else if (!/^(https?:|\/\/)/i.test(href)) {
        return;
      }
      a.target = "_blank";
      a.rel = "noopener";
    });

    root.querySelectorAll("table").forEach((table) => {
      const wrap = document.createElement("div");
      wrap.className = "table-wrap";
      table.replaceWith(wrap);
      wrap.append(table);
    });

    root.querySelectorAll("pre").forEach((pre) => {
      const code = pre.querySelector("code");
      if (!code) return;
      const wrap = document.createElement("div");
      wrap.className = "code-wrap";
      pre.replaceWith(wrap);
      wrap.append(pre);

      const btn = document.createElement("button");
      btn.type = "button";
      btn.className = "code-copy";
      btn.textContent = "Copy";
      btn.addEventListener("click", () => copyText(code.textContent || "", btn));
      wrap.append(btn);
    });

    buildToc(root, page);
  }

  async function loadDoc(slug, targetHeading) {
    const page = DOC_PAGES.find((p) => p.slug === slug) || DOC_PAGES[0];
    state.docSlug = page.slug;
    document.title = `${page.title} | Tarang`;
    renderDocsNav();
    renderDocsPager(page.slug);
    docsEditLink.href = `${REPO_URL}/blob/main/${page.repoPath}`;

    const route = window.location.hash;
    let markdown = state.docCache.get(page.slug);
    if (markdown === undefined) {
      state.docLoaded = null;
      if (docsToc) docsToc.hidden = true;
      docsContent.innerHTML = '<p class="docs-loading">Loading documentation…</p>';
      try {
        const res = await fetch(page.file);
        if (!res.ok) throw new Error(`HTTP ${res.status}`);
        markdown = await res.text();
        state.docCache.set(page.slug, markdown);
      } catch {
        if (window.location.hash !== route) return;
        docsContent.innerHTML =
          '<p class="docs-loading">Could not load this page locally. Run the site build step or view the file on GitHub.</p>';
        if (docsToc) docsToc.hidden = true;
        return;
      }
    }

    if (window.location.hash !== route) return;

    if (typeof window.marked !== "undefined" && typeof window.marked.parse === "function") {
      docsContent.innerHTML = window.marked.parse(markdown, { gfm: true, breaks: false });
    } else {
      const pre = document.createElement("pre");
      pre.textContent = markdown;
      docsContent.replaceChildren(pre);
    }

    enhanceDocDOM(docsContent, page);
    state.docLoaded = page.slug;

    if (targetHeading) {
      // Wait for the freshly rendered headings to be laid out before scrolling.
      requestAnimationFrame(() => {
        if (window.location.hash === route) scrollToHeading(targetHeading);
      });
    } else {
      window.scrollTo({ top: 0 });
    }
  }

  // ── Hash Router ─────────────────────────────────────────────────────────

  function applyRoute() {
    const raw = (window.location.hash || "#showcase").replace(/^#/, "");
    if (raw === "main-content") return;
    const parts = raw.split("/").filter(Boolean);
    const targetSection = parts[0] === "docs" ? "docs" : "showcase";
    const docKey = (parts[1] || "overview").toLowerCase();
    const slug = DOC_LINK_MAP[docKey] || DOC_LINK_MAP[`docs/${docKey}`] || docKey;
    const legacy = DOC_HEADING_ALIASES[`${slug}/${parts[2] || ""}`];
    const [targetDoc, targetHeading = ""] = legacy ? legacy.split("/") : [slug, parts[2]];

    state.section = targetSection;
    if (docsDrawer.open) docsDrawer.close();
    setFiltersOpen(false);

    sectionTabs.forEach((tab) => {
      const active = tab.dataset.section === targetSection;
      tab.classList.toggle("is-active", active);
      tab.setAttribute("aria-current", active ? "page" : "false");
    });

    if (targetSection === "docs") {
      if (zoomDialog && zoomDialog.open) closeZoom();
      pauseAllGridPlayers();
      viewShowcase.hidden = true;
      viewDocs.hidden = false;

      if (state.docLoaded === targetDoc) {
        // Same page: only the heading changed, so skip fetch and render.
        state.docSlug = targetDoc;
        const page = DOC_PAGES.find((p) => p.slug === targetDoc);
        if (page) document.title = `${page.title} | Tarang`;
        renderDocsNav();
        renderDocsPager(targetDoc);
        if (targetHeading) {
          requestAnimationFrame(() => scrollToHeading(targetHeading));
        } else {
          window.scrollTo({ top: 0 });
        }
        return;
      }

      loadDoc(targetDoc, targetHeading);
    } else {
      document.title = "Tarang: Animation library for terminal UIs";
      viewDocs.hidden = true;
      viewShowcase.hidden = false;
      syncAllGridPlayers();
    }
  }

  window.addEventListener("hashchange", applyRoute);

  // ── Keyboard Shortcuts ──────────────────────────────────────────────────

  document.addEventListener("keydown", (e) => {
    const inInput =
      document.activeElement &&
      (document.activeElement.tagName === "INPUT" ||
        document.activeElement.tagName === "TEXTAREA");

    if (zoomDialog && zoomDialog.open) {
      if (e.key === "ArrowLeft") {
        e.preventDefault();
        renderZoomAt(state.zoomIndex - 1);
      } else if (e.key === "ArrowRight") {
        e.preventDefault();
        renderZoomAt(state.zoomIndex + 1);
      } else if (e.key === "r" || e.key === "R") {
        e.preventDefault();
        if (zoomReplay) zoomReplay.click();
      }
      return;
    }

    if (e.key === "Escape" && filterToggle.getAttribute("aria-expanded") === "true") {
      e.preventDefault();
      setFiltersOpen(false);
      filterToggle.focus();
      return;
    }

    if (e.key === "/" && !inInput && state.section === "showcase") {
      e.preventDefault();
      if (searchInput) searchInput.focus();
      return;
    }

    if (e.key === "Escape" && inInput && document.activeElement === searchInput) {
      searchInput.value = "";
      state.query = "";
      applyFilters();
      searchInput.blur();
    }
  });

  // ── Boot ────────────────────────────────────────────────────────────────

  async function boot() {
    initTheme();
    initFunding();
    syncMobileLayout();
    renderDocsNav();
    applyRoute();

    try {
      const res = await fetch("casts/manifest.json");
      if (!res.ok) throw new Error(`HTTP ${res.status}`);
      const manifest = await res.json();
      state.allEffects = Array.isArray(manifest) ? manifest : [];
    } catch {
      if (effectGrid) {
        effectGrid.innerHTML =
          '<div class="terminal-skeleton">Run <code>go run ./scripts/gencasts -out site/casts</code> to generate recordings.</div>';
      }
      return;
    }

    let ready = state.allEffects.filter((fx) => fx.ready);
    if (ready.length === 0) ready = state.allEffects.slice();
    state.readyEffects = ready;

    renderCategoryChips();
    renderGallery();
    renderEffectsNav();
    renderWip();
    applyFilters();
  }

  if (document.readyState === "loading") {
    document.addEventListener("DOMContentLoaded", boot);
  } else {
    boot();
  }
})();
