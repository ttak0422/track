-- Explicit, read-only snapshots. Opening a note never evaluates a query.
local api = vim.api
local config = require("track.config")
local util = require("track.util")
local ns = api.nvim_create_namespace("track_preview")
local views = {}
local M = {}

local function warn(text)
   vim.notify("track: " .. text, vim.log.levels.WARN)
end

-- Let the Markdown parser distinguish executable blocks from examples nested
-- in longer fences. Anchor the result to the closing delimiter.
local function query_at(buf, row, col)
   local parser = vim.treesitter.get_parser(buf, "markdown", { error = false })
   if not parser then return nil, "queryPreview requires the Markdown parser" end
   local tree = parser:parse()[1]
   local node = tree:root():named_descendant_for_range(row, col, row, col)
   while node and node:type() ~= "fenced_code_block" do node = node:parent() end
   local lang, body, last
   if node then
      for child in node:iter_children() do
         if child:type() == "info_string" then
            lang = vim.treesitter.get_node_text(child, buf):match("^%S+")
         elseif child:type() == "code_fence_content" then
            body = vim.trim(vim.treesitter.get_node_text(child, buf))
         elseif child:type() == "fenced_code_block_delimiter" and body then
            last = child:start()
         end
      end
   end
   if lang ~= "track-query" or not last or body == "" then
      return nil, "place the cursor in a complete track-query block"
   end
   local saved = body:match("^saved:%s*(.+)$")
   if saved then return last, { "query", "--saved", saved } end
   return last, { "query", "--", body }
end

local function cell(value)
   local s = value:gsub("%c", " ")
   if vim.fn.strdisplaywidth(s) <= 24 then return s end
   s = vim.fn.strcharpart(s, 0, 23, true)
   while vim.fn.strdisplaywidth(s) > 23 do
      s = vim.fn.strcharpart(s, 0, vim.fn.strchars(s, true) - 1, true)
   end
   return s .. "…"
end

local function query(view, data)
   local lines, widths = {}, {}
   local function add(values, hl)
      local line = {}
      for i = 1, math.min(4, #values) do
         local text = cell(values[i])
         widths[i] = math.max(widths[i] or 0, vim.fn.strdisplaywidth(text))
         line[i] = { text, hl }
      end
      lines[#lines + 1] = line
   end
   add(data.columns, "Title")
   for i = 1, math.min(5, data.count) do add(data.rows[i].cells, "Normal") end
   for _, line in ipairs(lines) do
      for i, chunk in ipairs(line) do
         chunk[1] = chunk[1] .. (" "):rep(widths[i] - vim.fn.strdisplaywidth(chunk[1]) + 2)
      end
   end
   local count = ("%d %s"):format(data.count, data.count == 1 and "row" or "rows")
   if #data.columns > 4 then count = count .. " · first 4 columns" end
   if data.count > 5 then count = count .. " · first 5 shown" end
   lines[#lines + 1] = { { count, "Comment" } }
   api.nvim_buf_set_extmark(view.buf, ns, view.row, 0, { virt_lines = lines })
end

local function tasks(view, data)
   local p = data.progress
   local buf, row, gui = view.buf, view.row, view.gui
   local col = #api.nvim_buf_get_lines(buf, row, row + 1, false)[1]
   local labels = {}
   local function tag(label, target)
      if not gui or type(gui.tag) ~= "function" then
         table.insert(labels, 1, { "  " .. label, target and "Special" or "Comment" })
         return
      end
      local function jump()
         if not view.current() then return end
         local win = vim.fn.bufwinid(buf)
         if win ~= -1 and target.line <= api.nvim_buf_line_count(buf) then
            api.nvim_set_current_win(win)
            api.nvim_win_set_cursor(win, { target.line, 0 })
         end
      end
      table.insert(view.remove, gui.tag(buf, row, col, {
         text = label, radius = 8, virt_text_pos = "eol", on_click = target and jump,
      }))
   end
   -- Only numbers enter the SVG. The text summary also works if all image
   -- slots are occupied, or the installed GUI lacks inline SVG support.
   if gui and type(gui.svg) == "function" then
      local source = ([[<svg xmlns="http://www.w3.org/2000/svg" width="112" height="24">
         <rect x="6" y="8" width="100" height="8" rx="4" fill="#8796a8" opacity=".35"/>
         <rect x="6" y="8" width="%d" height="8" rx="4" fill="#27b099"/>
      </svg>]]):format(math.floor(100 * p.done / p.total))
      local ok, remove = pcall(gui.svg, buf, row, col, { source = source, width = 9, virt_text_pos = "eol" })
      if ok then table.insert(view.remove, remove) end
   end
   local priority, due
   for _, task in ipairs(data.items) do
      if not task.done then
         if task.priority and (not priority or task.priority < priority.priority) then priority = task end
         if task.due and (not due or task.due < due.due) then due = task end
      end
   end
   -- Extmarks at the same byte appear newest first. Keep the number
   -- beside the progress bar, even when a long line clips the last label.
   if due then tag("Due " .. due.due, due) end
   if priority then tag("#" .. priority.priority, priority) end
   if p.cancelled > 0 then tag(p.cancelled .. " cancelled") end
   tag(("%d/%d done"):format(p.done, p.total))
   if #labels > 0 then
      api.nvim_buf_set_extmark(buf, ns, row, 0, { virt_text = labels, virt_text_pos = "eol" })
   end
end

local function clear(buf)
   local view = views[buf]
   if not view then return end
   views[buf] = nil
   api.nvim_del_autocmd(view.autocmd)
   if view.cancel then view.cancel() end
   if api.nvim_buf_is_loaded(buf) then api.nvim_buf_clear_namespace(buf, ns, 0, -1) end
   for _, remove in ipairs(view.remove) do remove() end
end

function M.toggle(kind)
   local buf, gui = api.nvim_get_current_buf(), config.nagi()
   local path, root = api.nvim_buf_get_name(buf), util.vault_of(buf)
   if not root or vim.b[buf].track_editor_conflict or not util.canonical_path(buf):match("/%d+%.md$") then
      return warn("open a Track note to preview it")
   end
   local pos = api.nvim_win_get_cursor(0)
   local row, args = pos[1] - 1, nil
   if kind == "query" then
      row, args = query_at(buf, row, pos[2])
      if not row then return warn(args) end
   elseif vim.bo[buf].modified then
      return warn("save the note before previewing task progress")
   end
   local old = views[buf]
   clear(buf)
   if old and old.kind == kind and old.row == row then return end

   local tick = api.nvim_buf_get_changedtick(buf)
   local view = { buf = buf, gui = gui, row = row, kind = kind, remove = {} }
   views[buf] = view
   function view.current()
      return views[buf] == view and api.nvim_buf_is_loaded(buf) and config.nagi() == gui
         and api.nvim_buf_get_changedtick(buf) == tick and api.nvim_buf_get_name(buf) == path
         and not vim.b[buf].track_editor_conflict
   end
   view.autocmd = api.nvim_create_autocmd({
      "TextChanged", "TextChangedI", "TextChangedP", "BufFilePost", "BufWritePost", "BufUnload",
   }, { buffer = buf, callback = function(ev)
      if not ev.event:match("^TextChanged") or not view.current() then clear(buf) end
   end })
   local function render(data, err)
      view.cancel = nil
      if views[buf] ~= view then return end
      if not view.current() then return clear(buf) end
      if not data then clear(buf); return warn(err) end
      if kind == "tasks" and data.progress and data.progress.total == 0 then
         clear(buf)
         return warn("no tasks in this note")
      end
      local ok, problem = pcall(kind == "query" and query or tasks, view, data)
      if not ok then clear(buf); warn(tostring(problem)) end
   end
   if kind == "query" then
      view.cancel = require("track.client").run_json_async(args, render, { TRACK_VAULT = root })
   else
      local timeline = require("track.timeline").new(path)
      view.cancel = timeline.cancel
      timeline.refresh(function(err, snapshot) render(snapshot, err) end)
   end
end

return M
