(() => {
  "use strict";

  const REPO_URL = "https://github.com/vyrx-dev/tarang";
  const FEATURED_NAMES = ["beams", "waves", "matrix", "fireworks", "rain", "blackhole"];
  const CATEGORY_ORDER = [
    "Light & Sweeps",
    "Motion & Geometry",
    "Retro & Text",
    "Particles & Physics",
    "Organic & Weather",
    "Sci-Fi & Cosmic",
  ];

  const DOC_PAGES = [
    { slug: "overview", title: "Overview", file: "content/README.md", repoPath: "README.md" },
    { slug: "integration", title: "Integration", file: "content/INTEGRATION.md", repoPath: "docs/INTEGRATION.md" },
    { slug: "effects", title: "Effects", file: "content/EFFECTS.md", repoPath: "docs/EFFECTS.md" },
    { slug: "api", title: "API Reference", file: "content/API.md", repoPath: "docs/API.md" },
    { slug: "architecture", title: "Architecture", file: "content/ARCHITECTURE.md", repoPath: "docs/ARCHITECTURE.md" },
    { slug: "performance", title: "Performance", file: "content/PERF-BUDGETS.md", repoPath: "docs/PERF-BUDGETS.md" },
  ];

  const DOC_LINK_MAP = {
    "readme.md": "overview",
    "integration.md": "integration",
    "docs/integration.md": "integration",
    "effects.md": "effects",
    "docs/effects.md": "effects",
    "api.md": "api",
    "docs/api.md": "api",
    "architecture.md": "architecture",
    "docs/architecture.md": "architecture",
    "perf-budgets.md": "performance",
    "docs/perf-budgets.md": "performance",
  };

  const reducedMotion = window.matchMedia("(prefers-reduced-motion: reduce)").matches;

  const state = {
    section: "showcase",
    docSlug: "overview",
    effects: [],
    filtered: [],
    category: "All",
    query: "",
    stageIndex: 0,
    stagePlayer: null,
    cardPlayers: new Map(), // element -> { effect, player, visible }
    observer: null,
    docCache: new Map(),
  };

  // DOM refs
  const viewShowcase = document.getElementById("view-showcase");
  const viewDocs = document.getElementById("view-docs");
  const sectionTabs = document.querySelectorAll(".section-tab");

  const stageTitle = document.getElementById("stage-title");
  const stageCat = document.getElementById("stage-cat");
  const stageSummary = document.getElementById("stage-summary");
  const stageSnippet = document.getElementById("stage-snippet");
  const stageCopy = document.getElementById("stage-copy");
  const stagePlayerEl = document.getElementById("stage-player");
  const stagePrev = document.getElementById("stage-prev");
  const stageNext = document.getElementById("stage-next");
  const stageReplay = document.getElementById("stage-replay");
  const featuredStrip = document.getElementById("featured-strip");

  const filterBar = document.getElementById("filter-bar");
  const searchInput = document.getElementById("effect-search");
  const catalogCount = document.getElementById("catalog-count");
  const galleryGrid = document.getElementById("gallery-grid");
  const emptyState = document.getElementById("empty-state");

  const docsNav = document.getElementById("docs-nav");
  const docsContent = document.getElementById("docs-content");
  const docsEditLink = document.getElementById("docs-edit-link");

  const themeToggle = document.getElementById("theme-toggle");
  const metaThemeColor = document.getElementById("meta-theme-color");
  const footerSponsorOpen = document.getElementById("footer-sponsor-open");

  const sponsorOpen = document.getElementById("sponsor-open");
  const docsSupportOpen = document.getElementById("docs-support-open");
  const showcaseSupport = document.getElementById("showcase-support");
  const showcaseSupportLinks = document.getElementById("showcase-support-links");
  const sponsorDialog = document.getElementById("sponsor-dialog");
  const sponsorClose = document.getElementById("sponsor-close");
  const sponsorModalLinks = document.getElementById("sponsor-modal-links");

  // ── Clipboard Helper ───────────────────────────────────────────────────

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
    const prev = btn.textContent;
    btn.textContent = "Copied";
    btn.classList.add("is-copied");
    clearTimeout(btn._copyTimer);
    btn._copyTimer = setTimeout(() => {
      btn.textContent = prev;
      btn.classList.remove("is-copied");
    }, 1400);
  }

  document.addEventListener("click", (e) => {
    const btn = e.target.closest("[data-copy]");
    if (!btn) return;
    copyText(btn.getAttribute("data-copy"), btn);
  });

  // ── Theme Toggle ───────────────────────────────────────────────────────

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

  // ── Funding / Sponsorship UI ───────────────────────────────────────────

  function initFunding() {
    const entries = (window.TARANG_FUNDING || []).filter(
      (item) => item && typeof item.url === "string" && /^https:\/\//.test(item.url.trim())
    );
    if (entries.length === 0) return;

    sponsorOpen.hidden = false;
    docsSupportOpen.hidden = false;
    showcaseSupport.hidden = false;
    if (footerSponsorOpen) footerSponsorOpen.hidden = false;

    const openDialog = () => {
      if (typeof sponsorDialog.showModal === "function") {
        sponsorDialog.showModal();
      } else {
        window.open(entries[0].url, "_blank", "noopener");
      }
    };

    sponsorOpen.addEventListener("click", openDialog);
    docsSupportOpen.addEventListener("click", openDialog);
    if (footerSponsorOpen) footerSponsorOpen.addEventListener("click", openDialog);
    sponsorClose.addEventListener("click", () => sponsorDialog.close());
    sponsorDialog.addEventListener("click", (e) => {
      if (e.target === sponsorDialog) sponsorDialog.close();
    });

    // End-of-gallery support buttons
    showcaseSupportLinks.replaceChildren(
      ...entries.map((item) => {
        const a = document.createElement("a");
        a.href = item.url;
        a.target = "_blank";
        a.rel = "noopener";
        a.className = "support-btn" + (item.primary ? " is-primary" : "");
        a.textContent = item.label;
        return a;
      })
    );

    // Modal rows
    sponsorModalLinks.replaceChildren(
      ...entries.map((item) => {
        const a = document.createElement("a");
        a.href = item.url;
        a.target = "_blank";
        a.rel = "noopener";
        a.className = "sponsor-item";

        const meta = document.createElement("span");
        const title = document.createElement("span");
        title.className = "sponsor-item-title";
        title.textContent = item.label;
        const note = document.createElement("span");
        note.className = "sponsor-item-note";
        note.textContent = item.note || "";
        meta.append(title, note);

        const arrow = document.createElement("span");
        arrow.className = "sponsor-item-arrow";
        arrow.setAttribute("aria-hidden", "true");
        arrow.textContent = "↗";

        a.append(meta, arrow);
        return a;
      })
    );
  }

  // ── Asciinema Player Helpers ───────────────────────────────────────────

  function safeDispose(player) {
    if (!player) return;
    try {
      player.pause();
    } catch {
      // ignore
    }
    try {
      player.dispose();
    } catch {
      // ignore
    }
  }

  function createPlayer(container, effect, opts) {
    if (typeof window.AsciinemaPlayer === "undefined") {
      container.innerHTML = '<div class="terminal-skeleton">Player unavailable</div>';
      return null;
    }
    container.replaceChildren();
    return window.AsciinemaPlayer.create(effect.cast, container, {
      cols: effect.width || 62,
      rows: effect.height || 9,
      fit: "width",
      loop: true,
      idleTimeLimit: 2,
      preload: true,
      ...opts,
    });
  }

  // ── Cinema Stage ───────────────────────────────────────────────────────

  function selectStage(index) {
    if (!state.effects.length) return;
    const n = state.effects.length;
    state.stageIndex = ((index % n) + n) % n;
    const fx = state.effects[state.stageIndex];

    stageTitle.textContent = fx.title;
    stageCat.textContent = fx.category;
    stageSummary.textContent = fx.summary;
    stageSnippet.textContent = fx.snippet;
    stageCopy.setAttribute("data-copy", fx.snippet);

    safeDispose(state.stagePlayer);
    state.stagePlayer = null;
    if (state.section === "showcase") {
      state.stagePlayer = createPlayer(stagePlayerEl, fx, {
        autoPlay: !reducedMotion,
        controls: "auto",
      });
    }

    featuredStrip.querySelectorAll(".featured-pill").forEach((pill) => {
      pill.classList.toggle("is-active", pill.dataset.name === fx.name);
    });
  }

  function renderFeaturedStrip() {
    const byName = new Map(state.effects.map((fx, i) => [fx.name, { fx, i }]));
    const pills = [];
    for (const name of FEATURED_NAMES) {
      const hit = byName.get(name);
      if (!hit) continue;
      const btn = document.createElement("button");
      btn.type = "button";
      btn.className = "featured-pill";
      btn.dataset.name = hit.fx.name;
      btn.textContent = hit.fx.title;
      btn.addEventListener("click", () => selectStage(hit.i));
      pills.push(btn);
    }
    featuredStrip.replaceChildren(...pills);
  }

  stagePrev.addEventListener("click", () => selectStage(state.stageIndex - 1));
  stageNext.addEventListener("click", () => selectStage(state.stageIndex + 1));
  stageReplay.addEventListener("click", () => {
    if (!state.stagePlayer) {
      selectStage(state.stageIndex);
      return;
    }
    state.stagePlayer.seek(0);
    state.stagePlayer.play();
  });

  // ── Gallery & Lazy Observer ────────────────────────────────────────────

  function disposeAllCards() {
    if (state.observer) {
      state.observer.disconnect();
      state.observer = null;
    }
    for (const entry of state.cardPlayers.values()) {
      safeDispose(entry.player);
    }
    state.cardPlayers.clear();
  }

  function pauseShowcasePlayers() {
    if (state.stagePlayer) {
      try {
        state.stagePlayer.pause();
      } catch {
        // ignore
      }
    }
    for (const entry of state.cardPlayers.values()) {
      if (entry.player) {
        try {
          entry.player.pause();
        } catch {
          // ignore
        }
      }
    }
  }

  function resumeShowcasePlayers() {
    if (!state.stagePlayer && state.effects.length) {
      selectStage(state.stageIndex);
    } else if (!reducedMotion && state.stagePlayer) {
      try {
        state.stagePlayer.play();
      } catch {
        // ignore
      }
    }
    if (reducedMotion) return;
    for (const entry of state.cardPlayers.values()) {
      if (entry.visible && entry.player) {
        try {
          entry.player.play();
        } catch {
          // ignore
        }
      }
    }
  }

  function mountCardPlayer(wrap, entry, autoPlay) {
    if (entry.player) return;
    entry.player = createPlayer(wrap, entry.effect, {
      autoPlay,
      controls: false,
    });
  }

  function setupCardObserver() {
    state.observer = new IntersectionObserver(
      (entries) => {
        for (const io of entries) {
          const entry = state.cardPlayers.get(io.target);
          if (!entry) continue;
          entry.visible = io.isIntersecting;

          if (io.isIntersecting) {
            if (state.section !== "showcase") continue;
            if (reducedMotion) {
              if (!entry.player && !io.target.querySelector(".reduced-play-btn")) {
                const btn = document.createElement("button");
                btn.type = "button";
                btn.className = "reduced-play-btn";
                btn.textContent = "Play preview";
                btn.addEventListener("click", () => mountCardPlayer(io.target, entry, true));
                io.target.replaceChildren(btn);
              }
            } else {
              if (!entry.player) {
                mountCardPlayer(io.target, entry, true);
              } else {
                try {
                  entry.player.play();
                } catch {
                  // ignore
                }
              }
            }
          } else if (entry.player) {
            try {
              entry.player.pause();
            } catch {
              // ignore
            }
          }
        }
      },
      { rootMargin: "140px 0px", threshold: 0.01 }
    );
  }

  function renderFilterBar() {
    const counts = new Map();
    for (const fx of state.effects) {
      counts.set(fx.category, (counts.get(fx.category) || 0) + 1);
    }

    const categories = ["All", ...CATEGORY_ORDER.filter((c) => counts.has(c))];
    const chips = categories.map((cat) => {
      const btn = document.createElement("button");
      btn.type = "button";
      btn.role = "tab";
      btn.className = "filter-chip" + (state.category === cat ? " is-active" : "");
      btn.setAttribute("aria-selected", String(state.category === cat));
      btn.textContent = cat;
      const countSpan = document.createElement("span");
      countSpan.className = "filter-count";
      countSpan.textContent = String(cat === "All" ? state.effects.length : counts.get(cat));
      btn.append(countSpan);
      btn.addEventListener("click", () => {
        state.category = cat;
        renderFilterBar();
        renderGallery();
      });
      return btn;
    });
    filterBar.replaceChildren(...chips);
  }

  function renderGallery() {
    disposeAllCards();
    setupCardObserver();

    const q = state.query.trim().toLowerCase();
    state.filtered = state.effects.filter((fx) => {
      if (state.category !== "All" && fx.category !== state.category) return false;
      if (!q) return true;
      return (
        fx.name.toLowerCase().includes(q) ||
        fx.title.toLowerCase().includes(q) ||
        fx.category.toLowerCase().includes(q) ||
        fx.summary.toLowerCase().includes(q)
      );
    });

    catalogCount.textContent =
      state.filtered.length === state.effects.length
        ? String(state.effects.length)
        : `${state.filtered.length} / ${state.effects.length}`;

    emptyState.hidden = state.filtered.length > 0;

    const indexByName = new Map(state.effects.map((fx, i) => [fx.name, i]));
    const frag = document.createDocumentFragment();

    for (const fx of state.filtered) {
      const card = document.createElement("article");
      card.className = "effect-card";

      const playerWrap = document.createElement("div");
      playerWrap.className = "card-player-wrap";
      playerWrap.innerHTML = '<div class="terminal-skeleton">Waiting…</div>';

      const entry = { effect: fx, player: null, visible: false };
      state.cardPlayers.set(playerWrap, entry);

      const foot = document.createElement("div");
      foot.className = "card-foot";

      const row = document.createElement("div");
      row.className = "card-row";

      const title = document.createElement("span");
      title.className = "card-title";
      title.textContent = fx.title;

      const actions = document.createElement("div");
      actions.className = "card-actions";

      const copyBtn = document.createElement("button");
      copyBtn.type = "button";
      copyBtn.className = "ghost-btn";
      copyBtn.setAttribute("data-copy", fx.snippet);
      copyBtn.title = "Copy Go snippet";
      copyBtn.textContent = "Copy";

      const replayBtn = document.createElement("button");
      replayBtn.type = "button";
      replayBtn.className = "ghost-btn";
      replayBtn.textContent = "Replay";
      replayBtn.addEventListener("click", () => {
        if (!entry.player) {
          mountCardPlayer(playerWrap, entry, true);
        } else {
          entry.player.seek(0);
          entry.player.play();
        }
      });

      const stageBtn = document.createElement("button");
      stageBtn.type = "button";
      stageBtn.className = "ghost-btn";
      stageBtn.textContent = "Stage";
      stageBtn.addEventListener("click", () => {
        selectStage(indexByName.get(fx.name) || 0);
        window.scrollTo({ top: 0, behavior: reducedMotion ? "auto" : "smooth" });
      });

      actions.append(copyBtn, replayBtn, stageBtn);
      row.append(title, actions);

      const summary = document.createElement("p");
      summary.className = "card-summary";
      summary.textContent = fx.summary;

      foot.append(row, summary);
      card.append(playerWrap, foot);
      frag.append(card);

      state.observer.observe(playerWrap);
    }

    galleryGrid.replaceChildren(frag);
  }

  searchInput.addEventListener("input", () => {
    state.query = searchInput.value;
    renderGallery();
  });

  // ── Docs Section ───────────────────────────────────────────────────────

  function renderDocsNav() {
    docsNav.replaceChildren(
      ...DOC_PAGES.map((page) => {
        const li = document.createElement("li");
        const a = document.createElement("a");
        a.href = `#docs/${page.slug}`;
        a.textContent = page.title;
        a.className = page.slug === state.docSlug ? "is-active" : "";
        li.append(a);
        return li;
      })
    );
  }

  function enhanceDocDOM(root, page) {
    // Rewrite relative images (e.g. docs/banner.svg -> banner.svg)
    root.querySelectorAll("img").forEach((img) => {
      const src = img.getAttribute("src") || "";
      if (src.endsWith("banner.svg")) {
        img.setAttribute("src", "banner.svg");
      }
    });

    // Rewrite relative Markdown and repository links cleanly
    root.querySelectorAll("a[href]").forEach((a) => {
      const href = a.getAttribute("href") || "";
      if (!href || href.startsWith("#") || /^(https?:|mailto:)/i.test(href)) {
        if (/^https?:/i.test(href)) {
          a.target = "_blank";
          a.rel = "noopener";
        }
        return;
      }

      const clean = href.replace(/^\.\//, "").replace(/^\.\.\//, "");
      const [filePart] = clean.split("#");
      const mapped = DOC_LINK_MAP[filePart.toLowerCase()];
      if (mapped) {
        a.setAttribute("href", `#docs/${mapped}`);
        return;
      }

      if (filePart.toLowerCase() === "llms.txt") {
        a.setAttribute("href", "llms.txt");
        a.target = "_blank";
        a.rel = "noopener";
        return;
      }

      // Link repo files (examples, LICENSE, CHANGELOG, ADRs) to GitHub
      const basePrefix = page.repoPath.startsWith("docs/") && !href.startsWith("../") ? "docs/" : "";
      const repoRel = href.startsWith("../") ? href.replace(/^\.\.\//, "") : basePrefix + clean;
      a.setAttribute("href", `${REPO_URL}/blob/main/${repoRel}`);
      a.target = "_blank";
      a.rel = "noopener";
    });

    // Wrap tables for safe mobile horizontal scroll
    root.querySelectorAll("table").forEach((table) => {
      const wrap = document.createElement("div");
      wrap.className = "table-wrap";
      table.replaceWith(wrap);
      wrap.append(table);
    });

    // Add Copy buttons to fenced code blocks
    root.querySelectorAll("pre").forEach((pre) => {
      const code = pre.querySelector("code");
      if (!code) return;
      const wrap = document.createElement("div");
      wrap.className = "code-wrap";
      pre.replaceWith(wrap);
      wrap.append(pre);

      const btn = document.createElement("button");
      btn.type = "button";
      btn.className = "ghost-btn code-copy";
      btn.textContent = "Copy";
      btn.addEventListener("click", () => copyText(code.textContent || "", btn));
      wrap.append(btn);
    });
  }

  async function loadDoc(slug) {
    const page = DOC_PAGES.find((p) => p.slug === slug) || DOC_PAGES[0];
    state.docSlug = page.slug;
    document.title = `${page.title} — Tarang`;
    renderDocsNav();
    docsEditLink.href = `${REPO_URL}/blob/main/${page.repoPath}`;

    let markdown = state.docCache.get(page.slug);
    if (markdown === undefined) {
      docsContent.innerHTML = '<p class="docs-loading">Loading documentation…</p>';
      try {
        const res = await fetch(page.file);
        if (!res.ok) throw new Error(`HTTP ${res.status}`);
        markdown = await res.text();
        state.docCache.set(page.slug, markdown);
      } catch {
        docsContent.innerHTML =
          '<p class="docs-loading">Could not load this page locally. Run the site build step or view the file on GitHub.</p>';
        return;
      }
    }

    if (typeof window.marked !== "undefined" && typeof window.marked.parse === "function") {
      docsContent.innerHTML = window.marked.parse(markdown, { gfm: true, breaks: false });
    } else {
      const pre = document.createElement("pre");
      pre.textContent = markdown;
      docsContent.replaceChildren(pre);
    }

    enhanceDocDOM(docsContent, page);
  }

  // ── Hash Router ────────────────────────────────────────────────────────

  function applyRoute() {
    const raw = (window.location.hash || "#showcase").replace(/^#/, "");
    const parts = raw.split("/").filter(Boolean);
    const targetSection = parts[0] === "docs" ? "docs" : "showcase";
    const targetDoc = parts[1] || "overview";

    state.section = targetSection;

    sectionTabs.forEach((tab) => {
      const active = tab.dataset.section === targetSection;
      tab.classList.toggle("is-active", active);
      tab.setAttribute("aria-current", active ? "page" : "false");
    });

    if (targetSection === "docs") {
      pauseShowcasePlayers();
      viewShowcase.hidden = true;
      viewDocs.hidden = false;
      loadDoc(targetDoc);
      window.scrollTo({ top: 0 });
    } else {
      document.title = "Tarang — Animation library for terminal UIs";
      viewDocs.hidden = true;
      viewShowcase.hidden = false;
      resumeShowcasePlayers();
    }
  }

  window.addEventListener("hashchange", applyRoute);

  // ── Keyboard Shortcuts ─────────────────────────────────────────────────

  document.addEventListener("keydown", (e) => {
    const inInput =
      document.activeElement &&
      (document.activeElement.tagName === "INPUT" ||
        document.activeElement.tagName === "TEXTAREA");

    if (e.key === "/" && !inInput && state.section === "showcase") {
      e.preventDefault();
      searchInput.focus();
      return;
    }

    if (e.key === "Escape" && inInput && document.activeElement === searchInput) {
      searchInput.value = "";
      state.query = "";
      renderGallery();
      searchInput.blur();
      return;
    }

    if (inInput || sponsorDialog.open || state.section !== "showcase") return;

    if (e.key === "ArrowLeft") {
      selectStage(state.stageIndex - 1);
    } else if (e.key === "ArrowRight") {
      selectStage(state.stageIndex + 1);
    } else if (e.key === "r" || e.key === "R") {
      stageReplay.click();
    }
  });

  // ── Boot ───────────────────────────────────────────────────────────────

  async function boot() {
    initTheme();
    initFunding();
    renderDocsNav();
    applyRoute();

    try {
      const res = await fetch("casts/manifest.json");
      if (!res.ok) throw new Error(`HTTP ${res.status}`);
      state.effects = await res.json();
    } catch {
      stagePlayerEl.innerHTML =
        '<div class="terminal-skeleton">Run <code>go run ./scripts/gencasts -out site/casts</code> to generate recordings.</div>';
      return;
    }

    renderFeaturedStrip();
    renderFilterBar();
    renderGallery();
    selectStage(0);
  }

  if (document.readyState === "loading") {
    document.addEventListener("DOMContentLoaded", boot);
  } else {
    boot();
  }
})();
