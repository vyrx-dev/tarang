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
    allEffects: [],
    readyEffects: [],
    readyByName: new Map(),
    category: "All",
    query: "",
    stageIndex: 0,
    stagePlayer: null,
    tocObserver: null,
    docCache: new Map(),
  };

  // ── DOM refs ────────────────────────────────────────────────────────────

  const viewShowcase = document.getElementById("view-showcase");
  const viewDocs = document.getElementById("view-docs");
  const sectionTabs = document.querySelectorAll(".section-tab");

  const stage = document.getElementById("stage");
  const stageTitle = document.getElementById("stage-title");
  const stageCat = document.getElementById("stage-cat");
  const stageColors = document.getElementById("stage-colors");
  const stageSummary = document.getElementById("stage-summary");
  const stageSnippet = document.getElementById("stage-snippet");
  const stageCopy = document.getElementById("stage-copy");
  const stagePlayerEl = document.getElementById("stage-player");
  const stagePrev = document.getElementById("stage-prev");
  const stageNext = document.getElementById("stage-next");
  const stageReplay = document.getElementById("stage-replay");
  const stageCount = document.getElementById("stage-count");

  const searchInput = document.getElementById("effect-search");
  const catalogCount = document.getElementById("catalog-count");
  const categoryChips = document.getElementById("category-chips");
  const effectIndex = document.getElementById("effect-index");
  const emptyState = document.getElementById("empty-state");
  const wipSection = document.getElementById("wip-section");
  const wipNote = document.getElementById("wip-note");
  const wipList = document.getElementById("wip-list");

  const docsNav = document.getElementById("docs-nav");
  const docsContent = document.getElementById("docs-content");
  const docsEditLink = document.getElementById("docs-edit-link");
  const docsToc = document.getElementById("docs-toc");
  const docsTocList = document.getElementById("docs-toc-list");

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

    // Icon buttons contain SVG children, so never touch their text content.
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

  // ── Funding / Sponsorship UI ────────────────────────────────────────────

  function initFunding() {
    const entries = (window.TARANG_FUNDING || []).filter(
      (item) => item && typeof item.url === "string" && /^https:\/\//.test(item.url.trim())
    );
    if (entries.length === 0) return;

    if (sponsorOpen) sponsorOpen.hidden = false;
    if (docsSupportOpen) docsSupportOpen.hidden = false;
    if (showcaseSupport) showcaseSupport.hidden = false;
    if (footerSponsorOpen) footerSponsorOpen.hidden = false;

    const openDialog = () => {
      if (sponsorDialog && typeof sponsorDialog.showModal === "function") {
        sponsorDialog.showModal();
      } else {
        window.open(entries[0].url, "_blank", "noopener");
      }
    };

    if (sponsorOpen) sponsorOpen.addEventListener("click", openDialog);
    if (docsSupportOpen) docsSupportOpen.addEventListener("click", openDialog);
    if (footerSponsorOpen) footerSponsorOpen.addEventListener("click", openDialog);
    if (sponsorClose) sponsorClose.addEventListener("click", () => sponsorDialog.close());
    if (sponsorDialog) {
      sponsorDialog.addEventListener("click", (e) => {
        if (e.target === sponsorDialog) sponsorDialog.close();
      });
    }

    // Inline support links, separated by middots.
    if (showcaseSupportLinks) {
      const nodes = [];
      entries.forEach((item, i) => {
        if (i > 0) nodes.push(document.createTextNode(" · "));
        const a = document.createElement("a");
        a.href = item.url;
        a.target = "_blank";
        a.rel = "noopener";
        a.textContent = item.label;
        nodes.push(a);
      });
      showcaseSupportLinks.replaceChildren(...nodes);
    }

    // Modal rows
    if (sponsorModalLinks) {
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
  }

  // ── Asciinema Player Helpers ────────────────────────────────────────────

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
      theme: "tarang",
      cols: effect.width || 96,
      rows: effect.height || 26,
      fit: "width",
      loop: true,
      preload: true,
      controls: false,
      autoPlay: !reducedMotion,
      ...opts,
    });
  }

  // ── Cinema Stage ────────────────────────────────────────────────────────

  function renderStageColors(colors) {
    if (!stageColors) return;
    const list = Array.isArray(colors) ? colors : [];
    stageColors.replaceChildren(
      ...list.map((hex) => {
        const dot = document.createElement("span");
        dot.className = "status-swatch";
        dot.style.background = hex;
        dot.title = hex;
        return dot;
      })
    );
  }

  function updateStageCount() {
    if (!stageCount) return;
    const total = state.readyEffects.length;
    const current = total ? state.stageIndex + 1 : 0;
    stageCount.textContent = `${String(current).padStart(2, "0")}/${String(total).padStart(2, "0")}`;
  }

  function updateActiveIndex() {
    const fx = state.readyEffects[state.stageIndex];
    if (!fx || !effectIndex) return;
    effectIndex.querySelectorAll(".fx").forEach((btn) => {
      btn.classList.toggle("is-active", btn.dataset.name === fx.name);
    });
  }

  function selectStage(index) {
    if (!state.readyEffects.length) return;
    const n = state.readyEffects.length;
    state.stageIndex = ((index % n) + n) % n;
    const fx = state.readyEffects[state.stageIndex];

    if (stageTitle) stageTitle.textContent = fx.title;
    if (stageCat) stageCat.textContent = fx.category;
    if (stageSummary) stageSummary.textContent = fx.summary;
    if (stageSnippet) stageSnippet.textContent = fx.snippet;
    if (stageCopy) stageCopy.setAttribute("data-copy", fx.snippet);
    renderStageColors(fx.colors);

    safeDispose(state.stagePlayer);
    state.stagePlayer = null;
    if (state.section === "showcase") {
      state.stagePlayer = createPlayer(stagePlayerEl, fx);
    }

    updateStageCount();
    updateActiveIndex();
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

  function pauseShowcasePlayers() {
    if (!state.stagePlayer) return;
    try {
      state.stagePlayer.pause();
    } catch {
      // ignore
    }
  }

  function resumeShowcasePlayers() {
    if (state.section !== "showcase") return;
    if (!state.readyEffects.length) return;
    if (!state.stagePlayer) {
      selectStage(state.stageIndex);
      return;
    }
    if (!reducedMotion) {
      try {
        state.stagePlayer.play();
      } catch {
        // ignore
      }
    }
  }

  // ── Effects Index ───────────────────────────────────────────────────────

  function effectMatches(fx, query) {
    if (!query) return true;
    return (
      fx.name.toLowerCase().includes(query) ||
      fx.title.toLowerCase().includes(query) ||
      fx.category.toLowerCase().includes(query) ||
      (fx.summary || "").toLowerCase().includes(query)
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
      btn.setAttribute("role", "tab");
      btn.setAttribute("aria-selected", String(state.category === cat));
      btn.textContent = cat;
      const count = document.createElement("span");
      count.className = "cat-chip-count";
      count.textContent = String(cat === "All" ? state.readyEffects.length : counts.get(cat) || 0);
      btn.append(count);
      btn.addEventListener("click", () => {
        state.category = cat;
        renderCategoryChips();
        applyFilters();
      });
      return btn;
    });
    categoryChips.replaceChildren(...chips);
  }

  function renderIndex() {
    if (!effectIndex) return;
    const groups = orderedCategories(state.readyEffects).map((category) => {
      const group = document.createElement("div");
      group.className = "index-group";
      group.dataset.category = category;

      const heading = document.createElement("h3");
      heading.className = "index-cat";
      heading.textContent = category;

      const list = document.createElement("ul");
      list.className = "index-names";

      for (const fx of state.readyEffects.filter((item) => item.category === category)) {
        const item = document.createElement("li");
        const btn = document.createElement("button");
        btn.type = "button";
        btn.className = "fx";
        btn.dataset.name = fx.name;
        btn.textContent = fx.title;
        btn.addEventListener("click", () => {
          const idx = state.readyEffects.findIndex((item) => item.name === fx.name);
          if (idx < 0) return;
          selectStage(idx);
          if (!stage) return;
          const rect = stage.getBoundingClientRect();
          const viewport = window.innerHeight || document.documentElement.clientHeight;
          if (rect.bottom < 0 || rect.top > viewport) {
            stage.scrollIntoView({
              behavior: reducedMotion ? "auto" : "smooth",
              block: "center",
            });
          }
        });
        item.append(btn);
        list.append(item);
      }

      group.append(heading, list);
      return group;
    });

    effectIndex.replaceChildren(...groups);
  }

  function applyFilters() {
    if (!effectIndex) return;
    const query = state.query.trim().toLowerCase();
    let matchedTotal = 0;

    effectIndex.querySelectorAll(".index-group").forEach((group) => {
      const category = group.dataset.category;
      const categoryMatch = state.category === "All" || category === state.category;
      group.hidden = !categoryMatch;
      if (!categoryMatch) return;

      let groupMatches = 0;
      group.querySelectorAll(".fx").forEach((btn) => {
        const fx = state.readyByName.get(btn.dataset.name);
        const match = !query || (fx && effectMatches(fx, query));
        btn.classList.toggle("is-dim", Boolean(query) && !match);
        if (match) groupMatches += 1;
      });

      group.classList.toggle("is-dim", Boolean(query) && groupMatches === 0);
      matchedTotal += groupMatches;
    });

    if (emptyState) emptyState.hidden = matchedTotal > 0;

    if (catalogCount) {
      if (query || state.category !== "All") {
        catalogCount.textContent = `${matchedTotal} / ${state.readyEffects.length}`;
      } else {
        catalogCount.textContent = String(state.readyEffects.length);
      }
    }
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

  function slugify(text) {
    return String(text || "")
      .toLowerCase()
      .replace(/[^\w\s-]/g, "")
      .trim()
      .replace(/\s+/g, "-")
      .replace(/-+/g, "-")
      .replace(/^-+|-+$/g, "");
  }

  function buildToc(root) {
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

    for (const heading of headings) {
      const base = slugify(heading.textContent) || "section";
      let id = base;
      let suffix = 2;
      while (used.has(id)) {
        id = `${base}-${suffix}`;
        suffix += 1;
      }
      used.add(id);
      heading.id = id;

      const li = document.createElement("li");
      const a = document.createElement("a");
      a.href = `#${id}`;
      a.textContent = heading.textContent;
      a.dataset.target = id;
      if (heading.tagName === "H3") a.classList.add("toc-h3");
      a.addEventListener("click", (e) => {
        // The hash router owns #docs/<slug>; never rewrite window.location.hash.
        e.preventDefault();
        const target = document.getElementById(id);
        if (target) {
          target.scrollIntoView({
            behavior: reducedMotion ? "auto" : "smooth",
            block: "start",
          });
        }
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
        let activeId = null;
        for (const heading of headings) {
          if (visible.has(heading.id)) {
            activeId = heading.id;
            break;
          }
        }
        if (!activeId) return;
        for (const link of links) {
          link.classList.toggle("is-active", link.dataset.target === activeId);
        }
      },
      { rootMargin: "-88px 0px -68% 0px", threshold: 0 }
    );
    headings.forEach((heading) => state.tocObserver.observe(heading));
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
      btn.className = "code-copy";
      btn.textContent = "Copy";
      btn.addEventListener("click", () => copyText(code.textContent || "", btn));
      wrap.append(btn);
    });

    buildToc(root);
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
        if (docsToc) docsToc.hidden = true;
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

  // ── Hash Router ─────────────────────────────────────────────────────────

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

  // ── Keyboard Shortcuts ──────────────────────────────────────────────────

  document.addEventListener("keydown", (e) => {
    const inInput =
      document.activeElement &&
      (document.activeElement.tagName === "INPUT" ||
        document.activeElement.tagName === "TEXTAREA");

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
      return;
    }

    if (inInput || (sponsorDialog && sponsorDialog.open) || state.section !== "showcase") return;

    if (e.key === "ArrowLeft") {
      selectStage(state.stageIndex - 1);
    } else if (e.key === "ArrowRight") {
      selectStage(state.stageIndex + 1);
    } else if (e.key === "r" || e.key === "R") {
      stageReplay.click();
    }
  });

  // ── Boot ────────────────────────────────────────────────────────────────

  async function boot() {
    initTheme();
    initFunding();
    renderDocsNav();
    applyRoute();

    try {
      const res = await fetch("casts/manifest.json");
      if (!res.ok) throw new Error(`HTTP ${res.status}`);
      const manifest = await res.json();
      state.allEffects = Array.isArray(manifest) ? manifest : [];
    } catch {
      stagePlayerEl.innerHTML =
        '<div class="terminal-skeleton">Run <code>go run ./scripts/gencasts -out site/casts</code> to generate recordings.</div>';
      return;
    }

    let ready = state.allEffects.filter((fx) => fx.ready);
    if (ready.length === 0) ready = state.allEffects.slice();
    state.readyEffects = ready;
    state.readyByName = new Map(ready.map((fx) => [fx.name, fx]));

    renderCategoryChips();
    renderIndex();
    renderWip();
    applyFilters();
    selectStage(0);
  }

  if (document.readyState === "loading") {
    document.addEventListener("DOMContentLoaded", boot);
  } else {
    boot();
  }
})();
