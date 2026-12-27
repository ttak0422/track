-- Track note decoration. Keep link resolution in the LSP and make cursor
-- movement independent of document length.
local api = vim.api
local config = require("track.config")
local prose = require("track.prose")
local ns = api.nvim_create_namespace("track_lsp_links")
local views = {}
local M = {}

-- Resolved ranges and Neovim columns both refer to UTF-8 bytes. The server
-- returns just the inner range, excluding the two brackets on either side.
local function highlight_links(buf, row, text, resolved, cursor)
   local conceal = config.options.conceal
   local init = 1
   while true do
      local s, e = text:find("%[%[[^%[%]]+%]%]", init)
      if not s then
         break
      end
      local open_start = s - 1 -- 0-based "[" of "[["
      local inner_start = s + 1 -- 0-based byte col just after "[["
      local inner_end = e - 2 -- 0-based exclusive end just before "]]"
      local is_resolved = resolved and resolved[inner_start] == inner_end

      -- Reveal (skip conceal for) the link the cursor sits on, so its raw text can be edited.
      local revealed = cursor ~= nil
         and cursor.row == row
         and cursor.col >= open_start
         and cursor.col < e

      local hl_start = inner_start
      if conceal and not revealed then
         -- A non-empty display alias ([[target|display]]) shows only "display".
         local inner = text:sub(s + 2, e - 2)
         local pipe = inner:find("|", 1, true)
         if pipe and pipe < #inner then
            hl_start = inner_start + pipe -- first byte after the "|"
         end
         -- Conceal the leading "[[" (plus "target|" when present) and the trailing "]]".
         api.nvim_buf_set_extmark(buf, ns, row, open_start, {
            end_col = hl_start,
            conceal = "",
            priority = 120,
         })
         api.nvim_buf_set_extmark(buf, ns, row, inner_end, {
            end_col = e,
            conceal = "",
            priority = 120,
         })
      end

      -- Only resolved links are underlined; an unresolved link stays plain and is flagged by the
      -- server's "unresolved-link" diagnostic instead.
      if is_resolved and inner_end > hl_start then
         api.nvim_buf_set_extmark(buf, ns, row, hl_start, {
            end_col = inner_end,
            hl_group = config.options.hl_group,
            priority = 120,
         })
      end
      init = e + 1
   end
end

-- Callout/admonition blockquotes ("> [!TYPE]", the five GitHub alert types the web renders as colored
-- boxes): the marker line gets a sign-column glyph and a colored "[!TYPE]", and every line of the
-- block gets a faint type-tinted background, so a callout reads as a box in the editor too. A
-- blockquote whose first line has no marker stays an ordinary quote.
local callout_glyphs = { NOTE = "ℹ", TIP = "✎", IMPORTANT = "★", WARNING = "▲", CAUTION = "⚠" }
local callout_hl = { NOTE = "TrackCalloutNote", TIP = "TrackCalloutTip", IMPORTANT = "TrackCalloutImportant", WARNING = "TrackCalloutWarning", CAUTION = "TrackCalloutCaution" }

local function highlight_callout(buf, row, text, continuing)
   if not text:match("^%s*>") then return end
   if continuing then
      api.nvim_buf_set_extmark(buf, ns, row, 0, {
         line_hl_group = "TrackCalloutBlock",
         priority = 90,
      })
      return true
   end
   local s, e, word = text:find("%[!([A-Za-z]+)%]")
   local typ = word and word:upper()
   if not callout_hl[typ] then return end
   api.nvim_buf_set_extmark(buf, ns, row, s - 1, {
      end_col = e,
      hl_group = callout_hl[typ],
      priority = 130,
   })
   api.nvim_buf_set_extmark(buf, ns, row, s - 1, {
      sign_text = callout_glyphs[typ],
      sign_hl_group = callout_hl[typ],
      priority = 140,
   })
   return true
end

-- current_cursor returns the cursor position (0-based row/col) when buf is shown in the current window.
-- It drives anti-conceal: the link under the cursor is revealed. Returns nil when conceal is off.
local function current_cursor(buf)
   if not config.options.conceal then
      return nil
   end
   local win = api.nvim_get_current_win()
   if api.nvim_win_get_buf(win) ~= buf then
      return nil
   end
   local pos = api.nvim_win_get_cursor(win)
   return { row = pos[1] - 1, col = pos[2] }
end

-- Neovim moves extmarks when lines shift. Keep their cached contexts and
-- resolution ranges at the same rows, including the old revealed link.
local function splice(v, first, old_last, last)
   local count, delta = #v.lines, last - old_last
   local function shift(rows, base)
      table.move(rows, old_last + base, count - 1 + base, last + base)
      for row = count + delta, count - 1 do rows[row + base] = nil end
   end
   shift(v.lines, 1)
   shift(v.fences, 0)
   shift(v.callouts, 0)
   shift(v.resolved, 0)
   for row = first, last - 1 do
      v.lines[row + 1] = ""
      v.fences[row], v.callouts[row], v.resolved[row] = nil, nil, nil
   end
   if v.cursor and v.cursor.row >= old_last then v.cursor.row = v.cursor.row + delta end
   if v.last and v.last > first then v.last = math.max(last, v.last + delta) end
end

local function watch(buf)
   local v = { buf = buf, resolved = {} }
   -- Only collect invalidations under textlock. Paint at the next text
   -- or cursor event, whichever Neovim delivers first.
   api.nvim_buf_attach(buf, false, {
      on_lines = function(_, _, _, first, old_last, last)
         if not v.lines then return end
         if old_last ~= last then splice(v, first, old_last, last) end
         v.first = math.min(v.first or first, first)
         v.last = math.max(v.last or last, last)
      end,
      on_reload = function() v.lines, v.resolved = nil, {} end,
      on_detach = function() views[buf] = nil end,
   })
   views[buf] = v
   return v
end

-- Return whether the next row starts in a different Markdown context.
local function paint(v, row)
   local text = v.lines[row + 1]
   local before = v.fences[row - 1]
   local fence = prose.next_fence(before, text)
   local callout
   if not before and not fence then
      highlight_links(v.buf, row, text, v.resolved[row], v.cursor)
      if not v.native then
         callout = highlight_callout(v.buf, row, text, v.callouts[row - 1])
      end
   end
   local changed = v.fences[row] ~= fence or v.callouts[row] ~= callout
   v.fences[row], v.callouts[row] = fence, callout
   return changed
end

local function repaint(v, row)
   api.nvim_buf_clear_namespace(v.buf, ns, row, row + 1)
   return paint(v, row)
end

local function update_text(v, dirty)
   local first, last = v.first, v.last
   v.first, v.last = nil, nil
   local lines = api.nvim_buf_get_lines(v.buf, first, last, true)
   for i, line in ipairs(lines) do
      local row = first + i - 1
      local old = v.lines[row + 1]
      -- Keep underlines on unchanged spans while waiting for the server.
      for start, finish in pairs(v.resolved[row] or {}) do
         if old:sub(start + 1, finish) ~= line:sub(start + 1, finish) then
            v.resolved[row][start] = nil
         end
      end
      v.lines[row + 1] = line
   end
   -- Whole-line replacements move right-gravity marks onto the next
   -- line, or past the final line at EOF. Clear those displaced marks too.
   last = math.min(last + 1, #v.lines)
   api.nvim_buf_clear_namespace(v.buf, ns, first, last == #v.lines and -1 or last)
   local changed
   for row = first, last - 1 do
      dirty[row] = nil
      changed = paint(v, row)
   end
   while changed and last < #v.lines do
      dirty[last] = nil
      changed = repaint(v, last)
      last = last + 1
   end
end

local function resolved_rows(links)
   local rows = {}
   for _, link in ipairs(links) do
      local range = link.range
      if range then
         local row = range.start.line
         rows[row] = rows[row] or {}
         rows[row][range.start.character] = range["end"].character
      end
   end
   return rows
end

-- A documentLink response can also arrive without any edits, for example
-- when scrolling after a target note was renamed by another process.
function M.render(buf, links)
   if not api.nvim_buf_is_loaded(buf) then return end
   local v = views[buf] or watch(buf)
   local previous = v.cursor
   v.cursor = current_cursor(buf)
   local native = config.nagi() ~= nil
   local opts = config.options
   if not v.lines or v.native ~= native or v.conceal ~= opts.conceal or v.hl ~= opts.hl_group then
      v.native, v.conceal, v.hl = native, opts.conceal, opts.hl_group
      v.lines = api.nvim_buf_get_lines(buf, 0, -1, false)
      v.first, v.last = nil, nil
      v.fences, v.callouts = {}, {}
      if links then v.resolved = resolved_rows(links) end
      api.nvim_buf_clear_namespace(buf, ns, 0, -1)
      for row = 0, #v.lines - 1 do paint(v, row) end
      return
   end

   local dirty = {}
   if not vim.deep_equal(previous, v.cursor) then
      if previous then dirty[previous.row] = true end
      if v.cursor then dirty[v.cursor.row] = true end
   end
   if v.first then update_text(v, dirty) end
   if links then
      local old = v.resolved
      v.resolved = resolved_rows(links)
      for row, ranges in pairs(v.resolved) do
         if not vim.deep_equal(old[row], ranges) then dirty[row] = true end
      end
      for row in pairs(old) do
         if not v.resolved[row] then dirty[row] = true end
      end
   end
   for row in pairs(dirty) do
      local line = v.lines[row + 1]
      if line and line:find("[[", 1, true) then repaint(v, row) end
   end
end

return M
