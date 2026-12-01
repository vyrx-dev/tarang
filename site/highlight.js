/* Tarang docs syntax highlighting: a tiny, dependency-free tokenizer. */
(function (global) {
  "use strict";

  var GO_KEYWORDS = set("package import func return type struct interface var const if else for range switch case default select go defer chan map break continue fallthrough goto");
  var GO_TYPES = set("bool byte rune string int int8 int16 int32 int64 uint uint8 uint16 uint32 uint64 uintptr float32 float64 complex64 complex128 error any comparable true false nil iota");
  var GO_BUILTINS = set("make len cap append copy min max new delete clear close panic recover");
  var PUNCT = "()[]{}.,;:+-*/%=&|!<>^~?";
  var NUMBER = /^(?:0[xX](?:[0-9a-fA-F_]+(?:\.[0-9a-fA-F_]*)?|\.[0-9a-fA-F_]+)(?:[pP][+-]?\d[\d_]*)?|0[bB][01_]+|0[oO][0-7_]+|(?:\d[\d_]*(?:\.[\d_]*)?|\.\d[\d_]*)(?:[eE][+-]?\d[\d_]*)?)/;
  var SHELL_HEX = /^#(?:[0-9a-fA-F]{3}|[0-9a-fA-F]{6}|[0-9a-fA-F]{8})(?=[\s;|&)'"]|$)/;
  var ENTITIES = { "&": "&amp;", "<": "&lt;", ">": "&gt;" };
  var ALIASES = {
    go: "go", golang: "go",
    bash: "shell", sh: "shell", shell: "shell", zsh: "shell", console: "shell",
    json: "json"
  };

  function set(list) {
    var out = {};
    list.split(" ").forEach(function (word) { out[word] = true; });
    return out;
  }

  function escapeHtml(text) {
    return text.replace(/[&<>]/g, function (ch) { return ENTITIES[ch]; });
  }

  function span(type, text) {
    return text ? '<span class="tok-' + type + '">' + escapeHtml(text) + "</span>" : "";
  }

  function readSpace(src, start) {
    var i = start + 1;
    while (i < src.length && /\s/.test(src[i])) i++;
    return i;
  }

  function readQuoted(src, start, quote, escapes) {
    var i = start + 1;
    if (quote === "`") {
      var rawEnd = src.indexOf("`", i);
      return rawEnd < 0 ? src.length : rawEnd + 1;
    }
    while (i < src.length) {
      var ch = src[i];
      if (escapes && ch === "\\") { i += 2; continue; }
      if (ch === quote) return i + 1;
      if (ch === "\n") return i;
      i++;
    }
    return i;
  }

  function readNumber(src, start) {
    var match = NUMBER.exec(src.slice(start));
    return match ? start + match[0].length : start + 1;
  }

  function highlightGo(src) {
    var out = "";
    var i = 0;
    while (i < src.length) {
      var ch = src[i];
      var end;
      if (/\s/.test(ch)) {
        end = readSpace(src, i);
        out += escapeHtml(src.slice(i, end));
      } else if (ch === "/" && src[i + 1] === "/") {
        end = src.indexOf("\n", i);
        end = end < 0 ? src.length : end;
        out += span("comment", src.slice(i, end));
      } else if (ch === "/" && src[i + 1] === "*") {
        end = src.indexOf("*/", i + 2);
        end = end < 0 ? src.length : end + 2;
        out += span("comment", src.slice(i, end));
      } else if (ch === '"' || ch === "'" || ch === "`") {
        end = readQuoted(src, i, ch, ch !== "`");
        out += span("string", src.slice(i, end));
      } else if (/[0-9]/.test(ch) || (ch === "." && /[0-9]/.test(src[i + 1] || ""))) {
        end = readNumber(src, i);
        out += span("number", src.slice(i, end));
      } else if (/[A-Za-z_]/.test(ch)) {
        end = i + 1;
        while (end < src.length && /[A-Za-z0-9_]/.test(src[end])) end++;
        var word = src.slice(i, end);
        var next = end;
        while (next < src.length && (src[next] === " " || src[next] === "\t")) next++;
        var isSelector = i > 0 && src[i - 1] === ".";
        var type = GO_KEYWORDS[word] ? "keyword" : GO_TYPES[word] ? "type"
          : GO_BUILTINS[word] ? "func" : src[next] === "(" ? "func"
          : isSelector ? (src[next] === "{" ? "type" : "")
          : /^[A-Z]/.test(word) ? "type" : "";
        out += type ? span(type, word) : escapeHtml(word);
      } else {
        end = i + 1;
        while (end < src.length && PUNCT.indexOf(src[end]) >= 0) {
          if (src[end] === "/" && (src[end + 1] === "/" || src[end + 1] === "*")) break;
          if (src[end] === "." && /[0-9]/.test(src[end + 1] || "")) break;
          end++;
        }
        out += span("punct", src.slice(i, end));
      }
      i = end;
    }
    return out;
  }

  function highlightShellLine(line) {
    var out = "";
    var i = 0;
    var command = true;
    while (i < line.length) {
      var ch = line[i];
      var end;
      if (/\s/.test(ch)) {
        end = readSpace(line, i);
        out += escapeHtml(line.slice(i, end));
      } else if (ch === "#" && (i === 0 || /[\s;|&(]/.test(line[i - 1])) && !SHELL_HEX.test(line.slice(i))) {
        out += span("comment", line.slice(i));
        break;
      } else if (ch === "#" && SHELL_HEX.test(line.slice(i))) {
        var hexMatch = SHELL_HEX.exec(line.slice(i));
        end = i + hexMatch[0].length;
        out += escapeHtml(hexMatch[0]);
        command = false;
      } else if (ch === "$" && line[i + 1] === " " && !line.slice(0, i).trim()) {
        out += span("punct", "$");
        end = i + 1;
      } else if (ch === '"' || ch === "'") {
        end = readQuoted(line, i, ch, ch === '"');
        out += span("string", line.slice(i, end));
      } else if (ch === "$") {
        end = i + 1;
        if (line[end] === "{") {
          var close = line.indexOf("}", end);
          end = close < 0 ? line.length : close + 1;
        } else {
          while (end < line.length && /[A-Za-z0-9_]/.test(line[end])) end++;
        }
        out += end > i + 1 ? span("type", line.slice(i, end)) : "";
        if (end === i + 1) { out += span("punct", ch); end = i + 1; }
      } else if (ch === "-" && /[A-Za-z-]/.test(line[i + 1] || "") && (i === 0 || /[\s|&;(]/.test(line[i - 1]))) {
        end = i + 1;
        while (end < line.length && /[A-Za-z0-9_-]/.test(line[end])) end++;
        out += span("type", line.slice(i, end));
      } else if (/[A-Za-z_]/.test(ch)) {
        end = i + 1;
        while (end < line.length && /[A-Za-z0-9_]/.test(line[end])) end++;
        var word = line.slice(i, end);
        if (line[end] === "=" && line[end + 1] !== "=") {
          out += span("type", word) + span("punct", "=");
          end++;
        } else {
          out += command ? span("keyword", word) : escapeHtml(word);
          command = false;
        }
      } else if (/[0-9]/.test(ch)) {
        end = i + 1;
        while (end < line.length && /[0-9._]/.test(line[end])) end++;
        out += span("number", line.slice(i, end));
      } else if (ch === "|" || ch === "&") {
        var doubled = line[i + 1] === ch;
        out += span("punct", doubled ? ch + ch : ch);
        end = i + (doubled ? 2 : 1);
        command = true;
      } else if (ch === ";" || "(){}[]<>=*,:".indexOf(ch) >= 0) {
        out += span("punct", ch);
        end = i + 1;
        if (ch === ";") command = true;
        if (ch === "=") command = false;
      } else {
        out += escapeHtml(ch);
        end = i + 1;
      }
      i = end;
    }
    return out;
  }

  function highlightShell(src) {
    return src.split("\n").map(highlightShellLine).join("\n");
  }

  function highlightJson(src) {
    var out = "";
    var i = 0;
    while (i < src.length) {
      var ch = src[i];
      var end;
      if (/\s/.test(ch)) {
        end = readSpace(src, i);
        out += escapeHtml(src.slice(i, end));
      } else if (ch === '"') {
        end = readQuoted(src, i, '"', true);
        var next = end;
        while (next < src.length && /\s/.test(src[next])) next++;
        out += span(src[next] === ":" ? "type" : "string", src.slice(i, end));
      } else if (ch === "-" || /[0-9]/.test(ch)) {
        var match = /^-?\d+(?:\.\d+)?(?:[eE][+-]?\d+)?/.exec(src.slice(i));
        end = match ? i + match[0].length : i + 1;
        out += match ? span("number", match[0]) : span("punct", ch);
      } else if (/[a-zA-Z]/.test(ch)) {
        var literal = /^(?:true|false|null)\b/.exec(src.slice(i));
        end = literal ? i + literal[0].length : i + 1;
        out += literal ? span("keyword", literal[0]) : escapeHtml(ch);
      } else {
        out += span("punct", ch);
        end = i + 1;
      }
      i = end;
    }
    return out;
  }

  function detectLanguage(code) {
    var classes = String(code.className || "").split(/\s+/);
    for (var i = 0; i < classes.length; i++) {
      if (classes[i].indexOf("language-") === 0) return classes[i].slice(9).toLowerCase();
    }
    return "";
  }

  function highlight(source, language) {
    var kind = ALIASES[String(language || "").toLowerCase()];
    return kind === "go" ? highlightGo(source)
      : kind === "shell" ? highlightShell(source)
      : kind === "json" ? highlightJson(source)
      : "";
  }

  function highlightAll(root) {
    if (!root || typeof root.querySelectorAll !== "function") return 0;
    var blocks = root.querySelectorAll("pre code");
    var count = 0;
    for (var i = 0; i < blocks.length; i++) {
      var code = blocks[i];
      if (code.getAttribute("data-highlighted")) continue;
      var language = detectLanguage(code);
      if (!language || !ALIASES[language]) continue;
      var html = highlight(code.textContent || "", language);
      if (!html) continue;
      code.innerHTML = html;
      code.setAttribute("data-highlighted", language);
      count++;
    }
    return count;
  }

  var api = { highlight: highlight, highlightAll: highlightAll };
  if (typeof module === "object" && module.exports) module.exports = api;
  global.TarangHighlight = api;
})(typeof window !== "undefined" ? window : this);
