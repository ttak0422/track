-- Follow a track link under the cursor.
-- Markdown action links are handled client-side; [[...]] links are resolved by the LSP.

local M = {}
local prose = require("track.prose")

local function wiki_link_at_cursor(line, col)
   local search_from = 1
   while true do
      local start_pos, end_pos = line:find("%[%[[^%[%]]+%]%]", search_from)
      if not start_pos then
         return false
      end
      if col >= start_pos and col <= end_pos then
         return true
      end
      -- The cursor on the "!" that prefixes a block include (![[...]]) should follow it too.
      -- Includes are block-level: the "!" sits right before the "[[" (start_pos) and must be the
      -- line's first non-space byte, so a "!" that merely precedes an inline [[...]] is untouched.
      if col == start_pos - 1 and line:sub(start_pos - 1, start_pos - 1) == "!"
         and line:sub(1, start_pos - 2):match("^%s*$") then
         return true
      end
      search_from = end_pos + 1
   end
end

local function current_context()
   local win = vim.api.nvim_get_current_win()
   local buf = vim.api.nvim_win_get_buf(win)
   local cursor = vim.api.nvim_win_get_cursor(win)
   local line = vim.api.nvim_buf_get_lines(buf, cursor[1] - 1, cursor[1], false)[1] or ""
   return {
      win = win,
      buf = buf,
      row = cursor[1],
      col = cursor[2] + 1,
      line = line,
   }
end

local function definition_params(ctx)
   return {
      textDocument = { uri = vim.uri_from_bufnr(ctx.buf) },
      position = {
         line = ctx.row - 1,
         character = ctx.col - 1,
      },
   }
end

local function location_uri(location)
   return location and (location.uri or location.targetUri)
end

local function location_range(location)
   return location and (location.range or location.targetSelectionRange or location.targetRange)
end

local function location_to_item(location)
   local uri = location_uri(location)
   local range = location_range(location)
   if not uri or not range or not range.start then
      return nil
   end
   return {
      filename = vim.uri_to_fname(tostring(uri)),
      lnum = range.start.line + 1,
      col = range.start.character,
   }
end

local function open_item(ctx, item)
   if not item or not item.filename then
      return
   end
   local function edit()
      if not require("track.editor_view").open(item.filename, { keepalt = true }) then
         return
      end
      if item.lnum then
         pcall(vim.api.nvim_win_set_cursor, 0, { item.lnum, item.col or 0 })
      end
   end
   if vim.api.nvim_win_is_valid(ctx.win) then
      vim.api.nvim_win_call(ctx.win, edit)
      pcall(vim.api.nvim_set_current_win, ctx.win)
   else
      edit()
   end
end

local function open_url(url)
   if type(vim.ui.open) ~= "function" then
      vim.notify("track: vim.ui.open is unavailable (needs Neovim 0.10+)", vim.log.levels.ERROR)
      return
   end
   pcall(vim.ui.open, url)
end

-- open_markdown_target follows a plain (non-action) Markdown link `[label](target)`. A URL opens with
-- the system handler; a bare domain (example.com) is assumed https unless a sibling file shadows it; an
-- existing relative/absolute path is edited in Neovim. Track action links (`<...>`) never reach here.
local function open_markdown_target(ctx, target)
   target = vim.trim(target or "")
   if target == "" then
      return
   end
   if target:match("^%a[%w+.-]*://") or target:match("^mailto:") then
      open_url(target)
      return
   end

   local dir = vim.fn.fnamemodify(require("track.util").canonical_path(ctx.buf), ":h")
   -- A bare domain such as example.com or example.com/path: treat as https unless a file of that name
   -- sits next to the note (so links to local files keep working).
   if target:match("^[%w-]+%.[%w.-]+") and not target:match("%s") then
      if dir == "" or vim.fn.filereadable(dir .. "/" .. target) == 0 then
         open_url("https://" .. target)
         return
      end
   end

   local path = vim.fn.expand(target)
   if not path:match("^/") and dir ~= "" then
      path = dir .. "/" .. path
   end
   open_item(ctx, { filename = vim.fn.fnamemodify(path, ":p") })
end

local function open_locations(ctx, result)
   local locations = result or {}
   if locations.uri or locations.targetUri then
      locations = { locations }
   end

   local items = {}
   for _, location in ipairs(locations) do
      local item = location_to_item(location)
      if item then
         items[#items + 1] = item
      end
   end

   if #items == 0 then
      vim.notify("track: no link target found", vim.log.levels.INFO)
      return
   end
   if #items > 1 then
      vim.fn.setqflist({}, " ", { title = "track link targets", items = items })
      vim.cmd.copen()
      return
   end
   open_item(ctx, items[1])
end

function M.follow(ctx)
   ctx = ctx or current_context()
   local action = require("track.action")
   if action.run_markdown_link_at_cursor(ctx) then
      return
   end
   -- A plain Markdown link (URL or file, no `<...>` action) navigates client-side; only [[...]] links
   -- need the LSP. Checking here keeps `[foo](example.com)` from falling through to a "no target" miss.
   local link = action.markdown_link_at_cursor(ctx.line, ctx.col)
   if link and not link.action_target then
      open_markdown_target(ctx, link.target)
      return
   end
   local client = require("track.lsp").client(ctx.buf, "textDocument/definition")
   if not client then
      vim.notify("track: LSP definition is not ready for this buffer", vim.log.levels.INFO)
      return
   end
   client:request("textDocument/definition", definition_params(ctx), function(err, result)
      if err then
         vim.schedule(function()
            vim.notify("track: " .. tostring(err.message or err), vim.log.levels.ERROR)
         end)
         return
      end
      vim.schedule(function()
         open_locations(ctx, result)
      end)
   end, ctx.buf)
end

local function outline(ctx, fences, lines)
   local rows = {}
   for row, line in ipairs(lines) do
      if not fences[row - 1] and prose.heading(line) then rows[#rows + 1] = row end
   end
   vim.ui.select(rows, {
      prompt = "Note headings",
      format_item = function(row) return ("%d  %s"):format(row, vim.trim(lines[row])) end,
   }, function(row)
      if not row or not vim.api.nvim_win_is_valid(ctx.win) or vim.api.nvim_win_get_buf(ctx.win) ~= ctx.buf
         or vim.api.nvim_buf_get_changedtick(ctx.buf) ~= ctx.tick then return end
      vim.api.nvim_win_call(ctx.win, function()
         vim.api.nvim_win_set_cursor(ctx.win, { row, 0 })
         vim.cmd("normal! zv")
      end)
   end)
end

function M.smart_action()
   local ctx = current_context()
   local link = require("track.action").markdown_link_at_cursor(ctx.line, ctx.col) or wiki_link_at_cursor(ctx.line, ctx.col)
   local tag = not link and prose.tag_at(ctx.line, ctx.col)
   if not link and not tag and not prose.heading(ctx.line) then return "<CR>" end
   local fences, lines = prose.fenced_rows(ctx.buf)
   if fences[ctx.row - 1] then return "<CR>" end
   ctx.tick = vim.api.nvim_buf_get_changedtick(ctx.buf)
   -- <expr> runs under textlock. Pickers, actions, and edits must wait.
   vim.schedule(function()
      if vim.api.nvim_get_current_buf() ~= ctx.buf or vim.api.nvim_buf_get_changedtick(ctx.buf) ~= ctx.tick then return end
      if link then M.follow(ctx)
      elseif tag then require("track.title").search_tag(ctx.buf, tag)
      else outline(ctx, fences, lines) end
   end)
   return ""
end

return M
