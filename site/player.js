/*
 * Tarang showcase player.
 *
 * A zero-dependency, canvas-based renderer for asciinema v2 cast files.
 * Parses ANSI output into cell diffs once, shares the result between every
 * view of the same cast, and repaints dirty cells from a single rAF loop.
 */
(function (root) {
  "use strict";

  var DEFAULT_FG = "#d4d4d8";
  var DEFAULT_BG = "#0a0a0c";
  var FONT_STACK =
    '"Geist Mono", ui-monospace, SFMono-Regular, Menlo, Consolas, monospace';

  var ATTR_BOLD = 1;
  var ATTR_DIM = 2;
  var ATTR_ITALIC = 4;
  var ATTR_UNDERLINE = 8;
  var ATTR_REVERSE = 16;

  var MAX_DPR = 2;
  var MAX_FRAME_DT = 0.1;
  var BLOCK_CHAR = "\u2588";

  var castCache = new Map();

  // ---------------------------------------------------------------------
  // Cast parsing
  // ---------------------------------------------------------------------

  function createGrid(cols, rows) {
    var n = cols * rows;
    return {
      cols: cols,
      rows: rows,
      n: n,
      ch: new Array(n).fill(" "),
      fg: new Uint32Array(n),
      bg: new Uint32Array(n),
      attr: new Uint8Array(n),
    };
  }

  function clearGrid(grid) {
    grid.ch.fill(" ");
    grid.fg.fill(0);
    grid.bg.fill(0);
    grid.attr.fill(0);
  }

  function parseCast(text, fallbackCols, fallbackRows) {
    if (typeof text !== "string") throw new Error("Invalid cast payload");
    if (text.charCodeAt(0) === 0xfeff) text = text.slice(1);

    var lines = text.split(/\r?\n/);
    var header = null;
    var start = 0;

    for (var i = 0; i < lines.length; i++) {
      if (!lines[i].trim()) continue;
      try {
        header = JSON.parse(lines[i]);
      } catch (err) {
        throw new Error("Invalid cast header");
      }
      start = i + 1;
      break;
    }

    if (!header || typeof header !== "object") {
      throw new Error("Invalid cast header");
    }

    var cols = header.width || fallbackCols || 76;
    var rows = header.height || fallbackRows || 24;
    if (!(cols > 0) || !(rows > 0)) throw new Error("Invalid cast size");

    var colors = [null];
    var colorMap = new Map();
    var frames = [];
    var finalGrid = createGrid(cols, rows);
    var duration = 0;

    var cx = 0;
    var cy = 0;
    var fgIdx = 0;
    var bgIdx = 0;
    var attr = 0;

    var frame = null;

    function internColor(r, g, b) {
      var key = "rgb(" + r + "," + g + "," + b + ")";
      var idx = colorMap.get(key);
      if (idx === undefined) {
        idx = colors.length;
        colors.push(key);
        colorMap.set(key, idx);
      }
      return idx;
    }

    function setCell(idx, ch, fgi, bgi, at) {
      finalGrid.ch[idx] = ch;
      finalGrid.fg[idx] = fgi;
      finalGrid.bg[idx] = bgi;
      finalGrid.attr[idx] = at;
    }

    function emit(idx, ch, fgi, bgi, at) {
      frame.ops.push([idx, ch, fgi, bgi, at]);
      setCell(idx, ch, fgi, bgi, at);
    }

    function blankRowToEnd() {
      if (cy < 0 || cy >= rows) return;
      for (var x = cx; x < cols; x++) {
        if (x < 0) continue;
        emit(cy * cols + x, " ", 0, bgIdx, 0);
      }
    }

    function resetAttributes() {
      fgIdx = 0;
      bgIdx = 0;
      attr = 0;
    }

    function clearScreen() {
      frame.clear = true;
      frame.ops.length = 0;
      clearGrid(finalGrid);
      resetAttributes();
      cx = 0;
      cy = 0;
    }

    function cursorTo(params) {
      var parts = params ? params.split(";") : [];
      var row = parts.length > 0 ? parseInt(parts[0], 10) : 1;
      var col = parts.length > 1 ? parseInt(parts[1], 10) : 1;
      if (!(row > 0)) row = 1;
      if (!(col > 0)) col = 1;
      cy = row - 1;
      cx = col - 1;
    }

    function applySgr(params) {
      var parts = params === "" ? ["0"] : params.split(";");
      for (var p = 0; p < parts.length; p++) {
        var n = parts[p] === "" ? 0 : parseInt(parts[p], 10);
        if (!isFinite(n)) continue;

        if (n === 0) {
          resetAttributes();
        } else if (n === 1) {
          attr |= ATTR_BOLD;
        } else if (n === 2) {
          attr |= ATTR_DIM;
        } else if (n === 3) {
          attr |= ATTR_ITALIC;
        } else if (n === 4) {
          attr |= ATTR_UNDERLINE;
        } else if (n === 7) {
          attr |= ATTR_REVERSE;
        } else if (n === 22) {
          attr &= ~(ATTR_BOLD | ATTR_DIM);
        } else if (n === 23) {
          attr &= ~ATTR_ITALIC;
        } else if (n === 24) {
          attr &= ~ATTR_UNDERLINE;
        } else if (n === 27) {
          attr &= ~ATTR_REVERSE;
        } else if (n === 39) {
          fgIdx = 0;
        } else if (n === 49) {
          bgIdx = 0;
        } else if (n === 38 && parts[p + 1] === "2" && p + 4 < parts.length) {
          var fr = parseInt(parts[p + 2], 10);
          var fg = parseInt(parts[p + 3], 10);
          var fb = parseInt(parts[p + 4], 10);
          if (isFinite(fr) && isFinite(fg) && isFinite(fb)) {
            fgIdx = internColor(fr, fg, fb);
          }
          p += 4;
        } else if (n === 48 && parts[p + 1] === "2" && p + 4 < parts.length) {
          var br = parseInt(parts[p + 2], 10);
          var bg = parseInt(parts[p + 3], 10);
          var bb = parseInt(parts[p + 4], 10);
          if (isFinite(br) && isFinite(bg) && isFinite(bb)) {
            bgIdx = internColor(br, bg, bb);
          }
          p += 4;
        }
      }
    }

    function handleCsi(params, finalChar) {
      if (finalChar === "H" || finalChar === "f") {
        cursorTo(params);
      } else if (finalChar === "J") {
        if (params === "2" || params === "3") clearScreen();
      } else if (finalChar === "K") {
        if (params === "" || params === "0") blankRowToEnd();
      } else if (finalChar === "m") {
        applySgr(params);
      }
    }

    function writeText(chunk) {
      for (var ch of chunk) {
        if (ch === "\r") {
          cx = 0;
          continue;
        }
        if (ch === "\n") {
          cy += 1;
          cx = 0;
          continue;
        }
        if (cx >= 0 && cx < cols && cy >= 0 && cy < rows) {
          emit(cy * cols + cx, ch, fgIdx, bgIdx, attr);
        }
        cx += 1;
      }
    }

    function writeData(data) {
      var i = 0;
      var len = data.length;

      while (i < len) {
        var code = data.charCodeAt(i);

        if (code === 27) {
          if (data.charCodeAt(i + 1) !== 91) {
            i += 1;
            continue;
          }

          var j = i + 2;
          while (j < len) {
            var cj = data.charCodeAt(j);
            if (cj >= 0x40 && cj <= 0x7e) break;
            j += 1;
          }
          if (j >= len) break;

          handleCsi(data.slice(i + 2, j), data[j]);
          i = j + 1;
          continue;
        }

        var end = data.indexOf("\x1b[", i);
        if (end < 0) end = len;
        writeText(data.slice(i, end));
        i = end;
      }
    }

    for (var li = start; li < lines.length; li++) {
      var line = lines[li];
      if (!line.trim()) continue;

      var ev;
      try {
        ev = JSON.parse(line);
      } catch (err) {
        continue;
      }
      if (!Array.isArray(ev) || ev.length < 3) continue;

      var t = Number(ev[0]);
      if (isFinite(t) && t > duration) duration = t;

      if (ev[1] !== "o" || typeof ev[2] !== "string") continue;

      frame = { t: isFinite(t) ? t : duration, clear: false, ops: [] };

      writeData(ev[2]);

      if (frame.clear || frame.ops.length > 0) {
        frames.push(frame);
      }
      frame = null;
    }

    if (!(duration > 0) && frames.length > 0) {
      duration = frames[frames.length - 1].t;
    }

    return {
      cols: cols,
      rows: rows,
      frames: frames,
      colors: colors,
      duration: duration,
      finalCells: finalGrid,
    };
  }

  function getCast(castUrl, fallbackCols, fallbackRows) {
    var cached = castCache.get(castUrl);
    if (cached) return cached;

    var promise = fetch(castUrl)
      .then(function (res) {
        if (!res.ok) throw new Error("HTTP " + res.status);
        return res.text();
      })
      .then(function (text) {
        return parseCast(text, fallbackCols, fallbackRows);
      })
      .catch(function (err) {
        castCache.delete(castUrl);
        throw err;
      });

    castCache.set(castUrl, promise);
    return promise;
  }

  function prefetch(castUrl) {
    return getCast(castUrl);
  }

  // ---------------------------------------------------------------------
  // Shared animation loop
  // ---------------------------------------------------------------------

  var activePlayers = new Set();
  var rafId = 0;

  function ensureLoop() {
    if (rafId || activePlayers.size === 0) return;
    rafId = requestAnimationFrame(tickAll);
  }

  function tickAll(now) {
    rafId = 0;
    for (var player of activePlayers) {
      player.tick(now);
    }
    if (activePlayers.size > 0) {
      rafId = requestAnimationFrame(tickAll);
    }
  }

  // ---------------------------------------------------------------------
  // Canvas player
  // ---------------------------------------------------------------------

  function CanvasPlayer(container, castUrl, opts) {
    this.container = container;
    this.castUrl = castUrl;
    this.opts = Object.assign(
      {
        cols: 76,
        rows: 24,
        loop: true,
        autoPlay: true,
        posterFinal: false,
        speed: 1,
      },
      opts || {}
    );

    this.cols = this.opts.cols > 0 ? this.opts.cols : 76;
    this.rows = this.opts.rows > 0 ? this.opts.rows : 24;

    this.canvas = document.createElement("canvas");
    this.canvas.className = "term-canvas";
    this.canvas.setAttribute("aria-hidden", "true");
    this.ctx = this.canvas.getContext("2d", { alpha: false });

    container.replaceChildren(this.canvas);

    this.cast = null;
    this.grid = createGrid(this.cols, this.rows);
    this.dirty = new Uint8Array(this.grid.n);
    this.dirtyList = [];

    this.elapsedSec = 0;
    this.frameIdx = 0;
    this.playing = false;
    this.disposed = false;
    this.posterFinal = !!this.opts.posterFinal;
    this.speed = Number(this.opts.speed) > 0 ? Number(this.opts.speed) : 1;
    this.lastTickMs = 0;

    this.cellW = 0;
    this.cellH = 0;
    this.cssWidth = 0;
    this.cssHeight = 0;
    this.fontSize = 0;
    this.fontKey = -1;

    this.resizeObserver = null;
    if (typeof ResizeObserver !== "undefined") {
      this.resizeObserver = new ResizeObserver(this.handleResize.bind(this));
      this.resizeObserver.observe(container);
    }

    this.measure();

    var self = this;
    if (typeof document !== "undefined" && document.fonts && document.fonts.ready) {
      document.fonts.ready
        .then(function () {
          if (!self.disposed) self.measure();
        })
        .catch(function () {});
    }

    getCast(castUrl, this.cols, this.rows)
      .then(function (parsed) {
        if (self.disposed) return;
        self.initCast(parsed);
      })
      .catch(function () {
        if (self.disposed) return;
        self.showError();
      });
  }

  CanvasPlayer.prototype.showError = function () {
    if (!this.canvas) return;
    this.canvas.remove();
    var fallback = document.createElement("div");
    fallback.className = "terminal-skeleton";
    fallback.textContent = "Player unavailable";
    this.container.append(fallback);
  };

  CanvasPlayer.prototype.initCast = function (parsed) {
    this.cast = parsed;

    if (this.cols !== parsed.cols || this.rows !== parsed.rows) {
      this.cols = parsed.cols;
      this.rows = parsed.rows;
      this.grid = createGrid(this.cols, this.rows);
      this.dirty = new Uint8Array(this.grid.n);
      this.dirtyList = [];
      this.frameIdx = 0;
      this.elapsedSec = 0;
    }

    this.measure();

    if (this.posterFinal) {
      this.showFinalFrame();
      return;
    }

    this.resetToStart();
    if (this.opts.autoPlay) this.play();
  };

  CanvasPlayer.prototype.copyFinalFrame = function () {
    var src = this.cast.finalCells;
    var dst = this.grid;
    dst.ch = src.ch.slice();
    dst.fg.set(src.fg);
    dst.bg.set(src.bg);
    dst.attr.set(src.attr);
  };

  CanvasPlayer.prototype.showFinalFrame = function () {
    if (!this.cast) return;
    this.copyFinalFrame();
    this.frameIdx = this.cast.frames.length;
    this.elapsedSec = this.cast.duration;
    this.dirtyList.length = 0;
    this.dirty.fill(0);
    this.drawAll();
  };

  CanvasPlayer.prototype.measure = function () {
    if (this.disposed || !this.container || !this.canvas) return;

    var width = this.container.clientWidth;
    if (!width) {
      var rect = this.container.getBoundingClientRect();
      width = rect ? rect.width : 0;
    }
    if (!(width > 0)) return;

    this.cssWidth = width;
    this.cssHeight = (width / this.cols) * 1.92 * this.rows;

    var dpr = Math.min(window.devicePixelRatio || 1, MAX_DPR);
    this.dpr = dpr;
    this.devWidth = Math.max(1, Math.round(width * dpr));
    this.devHeight = Math.max(1, Math.round(this.cssHeight * dpr));
    this.cellW = this.devWidth / this.cols;
    this.cellH = this.devHeight / this.rows;

    this.canvas.width = this.devWidth;
    this.canvas.height = this.devHeight;
    this.canvas.style.width = width + "px";
    this.canvas.style.height = this.cssHeight + "px";

    // Draw directly in integer device pixels so fractional DPR / browser zoom
    // never antialiases cell boundaries or leaves 1px ghost seams on clear.
    this.ctx.setTransform(1, 0, 0, 1, 0, 0);
    this.ctx.textAlign = "center";
    this.ctx.textBaseline = "middle";

    this.calibrateFont();
    this.fillBackground();
    this.drawAll();
  };

  CanvasPlayer.prototype.handleResize = function () {
    this.measure();
  };

  CanvasPlayer.prototype.calibrateFont = function () {
    if (!(this.cellH > 0) || !(this.cellW > 0)) return;

    var fontSize = this.cellH * 0.8;
    this.ctx.font = fontSize + "px " + FONT_STACK;

    var measured = this.ctx.measureText("M").width;
    if (measured > 0.001) {
      fontSize *= this.cellW / measured;
    }

    var minSize = this.cellH * 0.35;
    var maxSize = this.cellH * 0.96;
    if (fontSize < minSize) fontSize = minSize;
    if (fontSize > maxSize) fontSize = maxSize;

    this.fontSize = fontSize;
    this.fontKey = -1;
    this.setFont(0);
  };

  CanvasPlayer.prototype.setFont = function (attr) {
    var key = 0;
    if (attr & ATTR_BOLD) key |= 1;
    if (attr & ATTR_ITALIC) key |= 2;
    if (key === this.fontKey) return;

    this.fontKey = key;
    var weight = key & 1 ? "600 " : "400 ";
    var style = key & 2 ? "italic " : "";
    this.ctx.font = style + weight + this.fontSize + "px " + FONT_STACK;
  };

  CanvasPlayer.prototype.fillBackground = function () {
    if (!this.ctx || !(this.devWidth > 0) || !(this.devHeight > 0)) return;
    this.ctx.fillStyle = DEFAULT_BG;
    this.ctx.fillRect(0, 0, this.devWidth, this.devHeight);
  };

  CanvasPlayer.prototype.drawAll = function () {
    if (!this.cast || !(this.devWidth > 0)) return;
    var n = this.grid.n;
    for (var i = 0; i < n; i++) this.drawCell(i);
  };

  CanvasPlayer.prototype.drawCell = function (idx) {
    var grid = this.grid;
    var cols = this.cols;
    var x = idx % cols;
    var y = (idx / cols) | 0;

    var fgi = grid.fg[idx];
    var bgi = grid.bg[idx];
    var attr = grid.attr[idx];

    if (attr & ATTR_REVERSE) {
      var tmp = fgi;
      fgi = bgi;
      bgi = tmp;
    }

    var fg = (fgi && this.cast.colors[fgi]) || DEFAULT_FG;
    var bg = (bgi && this.cast.colors[bgi]) || DEFAULT_BG;

    var px0 = Math.floor(x * this.cellW);
    var py0 = Math.floor(y * this.cellH);
    var pw = Math.floor((x + 1) * this.cellW) - px0;
    var ph = Math.floor((y + 1) * this.cellH) - py0;

    var ctx = this.ctx;
    ctx.fillStyle = bg;
    ctx.fillRect(px0, py0, pw, ph);

    var ch = grid.ch[idx];
    if (ch === " " || ch === "") return;

    if (ch === BLOCK_CHAR) {
      ctx.fillStyle = fg;
      if (attr & ATTR_DIM) ctx.globalAlpha = 0.55;
      ctx.fillRect(px0, py0, pw, ph);
      if (attr & ATTR_DIM) ctx.globalAlpha = 1;
      return;
    }

    // Clip every glyph strictly to its integer device-pixel cell rect so
    // tall/wide box-drawing and shade glyphs never bleed into neighbor cells.
    this.setFont(attr);
    ctx.save();
    ctx.beginPath();
    ctx.rect(px0, py0, pw, ph);
    ctx.clip();
    ctx.fillStyle = fg;
    if (attr & ATTR_DIM) ctx.globalAlpha = 0.55;
    ctx.fillText(ch, px0 + pw * 0.5, py0 + ph * 0.52);
    if (attr & ATTR_UNDERLINE) {
      var ulH = Math.max(1, Math.round(this.dpr || 1));
      ctx.fillRect(px0, py0 + ph - ulH, pw, ulH);
    }
    ctx.restore();
  };

  CanvasPlayer.prototype.applyFrame = function (frame) {
    if (!frame) return;
    if (frame.clear) {
      clearGrid(this.grid);
      this.fillBackground();
    }

    var dirty = this.dirty;
    var list = this.dirtyList;
    var ops = frame.ops;

    for (var i = 0; i < ops.length; i++) {
      var op = ops[i];
      var idx = op[0];
      this.grid.ch[idx] = op[1];
      this.grid.fg[idx] = op[2];
      this.grid.bg[idx] = op[3];
      this.grid.attr[idx] = op[4];
      if (!dirty[idx]) {
        dirty[idx] = 1;
        list.push(idx);
      }
    }
  };

  CanvasPlayer.prototype.flushDirty = function () {
    var list = this.dirtyList;
    var dirty = this.dirty;
    if (this.devWidth > 0) {
      for (var i = 0; i < list.length; i++) {
        var idx = list[i];
        dirty[idx] = 0;
        this.drawCell(idx);
      }
    } else {
      for (var j = 0; j < list.length; j++) {
        dirty[list[j]] = 0;
      }
    }
    list.length = 0;
  };

  CanvasPlayer.prototype.resetToStart = function () {
    if (!this.cast) return;
    var grid = this.grid;
    clearGrid(grid);
    this.dirtyList.length = 0;
    this.dirty.fill(0);
    this.frameIdx = 0;
    this.elapsedSec = 0;
    this.fillBackground();

    var frames = this.cast.frames;
    if (frames.length > 0 && frames[0].t <= 0) {
      this.applyFrame(frames[0]);
      this.frameIdx = 1;
    }
    this.flushDirty();
  };

  CanvasPlayer.prototype.advance = function () {
    if (!this.cast) return;

    var duration = this.cast.duration;
    var frames = this.cast.frames;

    if (duration > 0 && this.elapsedSec >= duration) {
      if (this.opts.loop) {
        this.elapsedSec = 0;
        this.frameIdx = 0;
        clearGrid(this.grid);
        this.dirtyList.length = 0;
        this.dirty.fill(0);
        this.fillBackground();

        if (frames.length > 0 && frames[0].t <= 0) {
          this.applyFrame(frames[0]);
          this.frameIdx = 1;
        }
        this.flushDirty();
        return;
      }

      this.elapsedSec = duration;
      while (this.frameIdx < frames.length && frames[this.frameIdx].t <= duration) {
        this.applyFrame(frames[this.frameIdx]);
        this.frameIdx += 1;
      }
      this.flushDirty();
      this.pause();
      return;
    }

    var applied = false;
    while (
      this.frameIdx < frames.length &&
      frames[this.frameIdx].t <= this.elapsedSec
    ) {
      this.applyFrame(frames[this.frameIdx]);
      this.frameIdx += 1;
      applied = true;
    }
    if (applied) this.flushDirty();
  };

  CanvasPlayer.prototype.tick = function (now) {
    if (this.disposed || !this.playing || !this.cast) return;

    var dt = (now - this.lastTickMs) / 1000;
    this.lastTickMs = now;
    if (!(dt > 0)) return;
    if (dt > MAX_FRAME_DT) dt = MAX_FRAME_DT;

    this.elapsedSec += dt * this.speed;
    this.advance();
  };

  CanvasPlayer.prototype.play = function () {
    if (this.disposed) return;
    this.opts.autoPlay = true;
    this.posterFinal = false;
    if (!this.cast) return;
    if (!(this.cast.duration > 0)) return;

    if (!this.opts.loop && this.elapsedSec >= this.cast.duration) {
      this.resetToStart();
    }

    if (this.playing) return;
    this.playing = true;
    this.lastTickMs = performance.now();
    activePlayers.add(this);
    ensureLoop();
  };

  CanvasPlayer.prototype.pause = function () {
    this.opts.autoPlay = false;
    if (!this.playing) return;
    this.playing = false;
    activePlayers.delete(this);
    if (activePlayers.size === 0 && rafId && typeof cancelAnimationFrame === "function") {
      cancelAnimationFrame(rafId);
      rafId = 0;
    }
  };

  CanvasPlayer.prototype.seek = function () {
    if (this.disposed) return;
    this.posterFinal = false;
    if (!this.cast) return;
    this.resetToStart();
  };

  CanvasPlayer.prototype.dispose = function () {
    if (this.disposed) return;
    this.pause();
    this.disposed = true;
    if (this.resizeObserver) {
      this.resizeObserver.disconnect();
      this.resizeObserver = null;
    }
    if (this.canvas) {
      this.canvas.width = 1;
      this.canvas.height = 1;
      this.canvas.remove();
      this.canvas = null;
    }
    this.ctx = null;
    this.cast = null;
    this.grid = null;
    this.dirty = null;
    this.dirtyList = null;
  };

  function create(container, castUrl, opts) {
    if (!container) return null;
    return new CanvasPlayer(container, castUrl, opts || {});
  }

  root.TarangPlayer = {
    create: create,
    prefetch: prefetch,
  };
})(typeof window !== "undefined" ? window : globalThis);
