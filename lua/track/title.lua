local api, uv = vim.api, vim.uv or vim.loop
local client = require("track.client")
local config = require("track.config")
local util = require("track.util")
local M = {}

local ns = api.nvim_create_namespace("track_title")
local notes = {}
local kinds = { page = "Page", note = "Page", record = "Record", journal = "Journal" }

local function current(buf, note)
   return notes[buf] == note and api.nvim_buf_is_loaded(buf)
      and api.nvim_buf_get_name(buf) == note.path and not vim.b[buf].track_editor_conflict
end

local function replace_marks(buf, note, marks)
   if api.nvim_buf_is_loaded(buf) then
      for scope, mark in pairs(note.marks) do
         if not marks[scope] then api.nvim_buf_del_extmark(buf, scope, mark.id) end
      end
   end
   note.marks = marks
end

local function release(buf, note)
   replace_marks(buf, note, {})
   note.badges = nil
   for _, remove in ipairs(note.remove) do remove() end
   note.remove = {}
end

local function header(note, info)
   -- Anchor the whole row to the window. An automatic sign column can appear
   -- during redraw, after layout, and would otherwise clip the last digits.
   local line = {}
   if info.textoff > 0 then table.insert(line, { string.rep(" ", info.textoff) }) end
   vim.list_extend(line, note.badges)
   local available = info.width - info.textoff - note.badge_width
   for _, dates in ipairs(note.dates) do
      local gap = available - api.nvim_strwidth(dates)
      if gap >= 2 then
         table.insert(line, { string.rep(" ", gap) })
         table.insert(line, { dates, "TrackNoteDates" })
         break
      end
   end
   return line
end

-- Virtual lines have no right-align option. Share the clickable chunks, but
-- scope the padding to each window when the same note is open in splits.
local function layout(buf)
   local note = notes[buf]
   if not note or not note.badges then return end
   local wins, marks = vim.fn.win_findbuf(buf), {}
   for _, win in ipairs(wins) do
      local scope = ns
      if #wins > 1 then
         scope = api.nvim_create_namespace("track_title." .. win)
         if not note.marks[scope] then api.nvim__ns_set(scope, { wins = { win } }) end
      end
      local info = vim.fn.getwininfo(win)[1]
      local mark = note.marks[scope]
      if not mark or mark.width ~= info.width or mark.textoff ~= info.textoff then
         local id = api.nvim_buf_set_extmark(buf, scope, 0, 0, {
            id = mark and mark.id, virt_lines = { header(note, info) },
            virt_lines_above = true, virt_lines_leftcol = true,
            -- Keep the header above edits at the start of line 1.
            right_gravity = false, priority = 90,
         })
         mark = { id = id, width = info.width, textoff = info.textoff }
      end
      marks[scope] = mark
   end
   replace_marks(buf, note, marks)

   -- A split starts with topfill=0. Reserve the row only at the top of the note.
   for _, win in ipairs(wins) do
      api.nvim_win_call(win, function()
         local view = vim.fn.winsaveview()
         if view.topline == 1 and view.topfill == 0 then
            view.topfill = 1
            vim.fn.winrestview(view)
         end
      end)
   end
end

function M.search_tag(buf, query)
   local vault = util.vault_of(buf)
   if not vault then return end
   local path = api.nvim_buf_get_name(buf)
   local function active()
      return api.nvim_get_current_buf() == buf and api.nvim_buf_get_name(buf) == path
         and not vim.b[buf].track_editor_conflict
   end
   -- Telescope uses the editor's launch vault. Keep a foreign note's search local
   -- to this subprocess, without changing the vault for subsequent commands.
   if uv.fs_realpath(vault) == uv.fs_realpath(vim.env.TRACK_VAULT or "")
      and pcall(require, "telescope") then
      return require("track.telescope").search_title({ query = query })
   end
   client.run_json_async({ "search", "--scope", "title", "--query", query }, function(data, err)
      if not active() then return end
      if not data then return vim.notify(err, vim.log.levels.ERROR) end
      vim.ui.select(data.results, {
         prompt = query, format_item = function(hit)
            return (hit.title or hit.path) .. (hit.vault and " [" .. hit.vault .. "]" or "")
         end,
      }, function(hit)
         if hit and active() then
            require("track.editor_view").open(hit.path)
         end
      end)
   end, { TRACK_VAULT = vault })
end

-- Tags belong to the virtual header. Never insert them into the first body line.
local function badges(buf, note, gui)
   local line, remove = {}, note.remove
   local function add(text, action, filled)
      if #line > 0 then table.insert(line, { " " }) end
      local function click()
         if remove ~= note.remove or not current(buf, note) then return end
         if api.nvim_get_current_buf() ~= buf then
            local win = vim.fn.bufwinid(buf)
            if win == -1 then return end
            api.nvim_set_current_win(win)
         end
         if current(buf, note) and api.nvim_get_current_buf() == buf then action() end
      end
      table.insert(line, util.tag_chunk(gui, remove, {
         buf = buf, text = text, radius = 8, on_click = click,
         foreground = filled and "bg" or nil, background = filled and "fg" or nil,
      }, filled and "Type" or "Comment"))
   end
   local function edit() require("track.meta").edit() end
   add(note.kind, edit, true)
   if note.count then
      add(note.count .. (note.count == 1 and " backlink" or " backlinks"), function()
         vim.cmd.Track("backlinks")
      end)
   end
   for i, tag in ipairs(note.tags) do
      if i > 3 then
         add("+" .. (#note.tags - 3), edit)
         break
      end
      local label = "#" .. tag:gsub("%c", " ")
      add(label, label:find("%s") and edit or function() M.search_tag(buf, label) end)
   end
   return line
end

function M.render(buf)
   local note = notes[buf]
   if not note or not current(buf, note) then return end
   release(buf, note)
   if not note.kind then return end
   note.badges = badges(buf, note, config.nagi())
   note.badge_width = 0
   for _, chunk in ipairs(note.badges) do
      note.badge_width = note.badge_width + api.nvim_strwidth(chunk[1])
   end
   layout(buf)
end

-- The metadata read and LSP startup may finish in either order. Only display
-- a count returned by the Track client attached to this particular note.
local function backlinks(buf)
   local note = notes[buf]
   if not note or not note.kind or not current(buf, note) then return end
   local request = {}
   note.request = request
   require("track.backlinks").for_buffer(buf, function(err, result)
      if not current(buf, note) or note.request ~= request then return end
      local count = not err and vim.islist(result) and #result or nil
      if note.count ~= count then
         note.count = count
         M.render(buf)
      end
   end)
end

-- Try both dates first, then just the last update in a narrower split.
-- The CLI's 'updated' flag reports a metadata edit. Use the Markdown mtime.
local function date_labels(created, path)
   local stat = uv.fs_stat(path)
   local updated = stat and os.date("Updated %Y-%m-%d %H:%M", stat.mtime.sec)
   if type(created) ~= "string" or not created:find("%S") then return { updated } end
   created = "Created " .. created:gsub("%c", " ")
   if not updated then return { created } end
   return { created .. " · " .. updated, updated }
end

local function detach(buf)
   local note = notes[buf]
   if not note then return end
   notes[buf] = nil
   if note.cancel then note.cancel() end
   release(buf, note)
end

local function load(buf, saved, background)
   if not api.nvim_buf_is_loaded(buf) then return end
   local path = api.nvim_buf_get_name(buf)
   if path == "" then return end
   if notes[buf] and notes[buf].path ~= path then detach(buf) end
   local note = notes[buf] or { path = path, remove = {}, marks = {} }
   notes[buf] = note
   if note.cancel then note.cancel(); note.cancel = nil end
   local function apply(meta)
      note.cancel = nil
      if not current(buf, note) or not meta or not meta.title then return end
      if meta.title == "" then return detach(buf) end
      note.title = meta.title
      note.id = meta.id
      local body = meta.path or path
      note.kind = kinds[vim.fn.fnamemodify(body, ":h:t")]
      note.tags = type(meta.tags) == "table" and meta.tags or {}
      note.properties = type(meta.props) == "table" and vim.tbl_count(meta.props) or 0
      note.dates = date_labels(meta.created, body)
      M.render(buf)
      backlinks(buf)
   end
   local args = { "meta", "--path", path }
   if saved or not background then
      note.queued = false
      apply(saved or client.run_json(args))
   elseif not note.queued then
      note.queued = true
      vim.schedule(function()
         if not note.queued then return end
         note.queued = false
         if not current(buf, note) then return end
         note.cancel = client.run_json_async(args, apply)
      end)
   end
end

-- FileType and the initial buffer scan can attach the same note while the
-- CLI is initializing a cold index. Share the read and let editing start.
function M.prefetch(buf)
   local note = notes[buf]
   if note and current(buf, note) and (note.queued or note.cancel) then return end
   load(buf, nil, true)
end

-- Explicit changes supersede any queued read. A metadata save already has
-- the current result, and terminal writes and renames refresh immediately.
function M.attach(buf, saved)
   load(buf, saved, config.nagi())
end

-- Return values only. Statusline consumers cannot mutate the header cache.
function M.metadata(buf)
   local note = notes[buf]
   if not note or not note.title or not current(buf, note) then return end
   return {
      id = note.id, title = note.title, kind = note.kind and note.kind:lower(),
      tags = #note.tags, properties = note.properties, backlinks = note.count,
   }
end

function M.copy_title()
   local note = notes[api.nvim_get_current_buf()]
   if not note or not note.title then
      vim.notify("track: no title cached for this buffer", vim.log.levels.INFO)
      return
   end
   vim.fn.setreg("+", note.title)
   vim.notify("track: copied title: " .. note.title, vim.log.levels.INFO)
end

function M.setup()
   api.nvim_set_hl(0, "TrackNoteDates", { default = true, link = "Comment" })
   local group = api.nvim_create_augroup(config.options.augroup .. "_title", { clear = true })
   api.nvim_create_autocmd("BufWritePost", {
      group = group, pattern = "*.md",
      callback = function(ev)
         if notes[ev.buf] and not vim.b[ev.buf].track_editor_conflict then M.attach(ev.buf) end
      end,
   })
   api.nvim_create_autocmd("BufEnter", {
      group = group, callback = function(ev) backlinks(ev.buf) end,
   })
   api.nvim_create_autocmd({ "LspAttach", "LspDetach" }, {
      group = group, callback = function(ev)
         local note = notes[ev.buf]
         if not note then return end
         local server = vim.lsp.get_client_by_id(ev.data.client_id)
         if not server or server.name ~= "track-lsp" then return end
         if ev.event == "LspAttach" then return backlinks(ev.buf) end
         note.request, note.count = nil, nil
         M.render(ev.buf)
      end,
   })
   api.nvim_create_autocmd({ "BufWinEnter", "WinEnter", "WinScrolled" }, {
      group = group, callback = function(ev)
         if not notes[ev.buf] then return end
         if ev.event == "WinScrolled" and vim.fn.line("w0", tonumber(ev.match)) ~= 1 then return end
         layout(ev.buf)
      end,
   })
   api.nvim_create_autocmd({ "WinResized", "VimResized" }, {
      group = group, callback = function()
         local visible = {}
         for _, buf in ipairs(vim.fn.tabpagebuflist()) do visible[buf] = true end
         for buf in pairs(visible) do layout(buf) end
      end,
   })
   api.nvim_create_autocmd("OptionSet", {
      group = group, pattern = { "number", "relativenumber", "numberwidth", "signcolumn", "foldcolumn", "statuscolumn" },
      callback = function() layout(api.nvim_get_current_buf()) end,
   })
   api.nvim_create_autocmd({ "BufUnload", "BufFilePost" }, {
      group = group, callback = function(ev) detach(ev.buf) end,
   })
end

return M
