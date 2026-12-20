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

local function release(buf, note)
   if note.mark and api.nvim_buf_is_loaded(buf) then api.nvim_buf_del_extmark(buf, ns, note.mark) end
   note.mark = nil
   for _, remove in ipairs(note.remove) do remove() end
   note.remove = {}
end

-- A split starts with topfill=0. Reserve the virtual rows only at the top of the note.
local function reserve_rows(buf)
   local note = notes[buf]
   if not note or not note.rows then return end
   for _, win in ipairs(vim.fn.win_findbuf(buf)) do
      api.nvim_win_call(win, function()
         local view = vim.fn.winsaveview()
         if view.topline == 1 and view.topfill < note.rows then
            view.topfill = note.rows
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
   if not note or not note.title or not current(buf, note) then return end
   release(buf, note)
   local lines = { { { note.title, config.options.title_hl } } }
   local gui = config.nagi()
   if note.kind then
      local labels = badges(buf, note, gui)
      if gui then
         lines[2] = labels
      else
         -- Keep the single title row and its scroll position in ordinary Neovim.
         table.insert(lines[1], { "  " })
         vim.list_extend(lines[1], labels)
      end
   end
   note.rows = #lines
   note.mark = api.nvim_buf_set_extmark(buf, ns, 0, 0, {
      virt_lines = lines, virt_lines_above = true,
      -- Keep the header above edits at the start of line 1.
      right_gravity = false, priority = 90,
   })
   reserve_rows(buf)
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

local function detach(buf)
   local note = notes[buf]
   if not note then return end
   notes[buf] = nil
   if note.cancel then note.cancel() end
   release(buf, note)
end

function M.attach(buf, saved)
   if not api.nvim_buf_is_loaded(buf) then return end
   local path = api.nvim_buf_get_name(buf)
   if path == "" then return end
   if notes[buf] and notes[buf].path ~= path then detach(buf) end
   local note = notes[buf] or { path = path, remove = {} }
   notes[buf] = note
   if note.cancel then note.cancel(); note.cancel = nil end
   local function apply(meta)
      note.cancel = nil
      if not current(buf, note) or not meta or not meta.title then return end
      if meta.title == "" then return detach(buf) end
      note.title = meta.title
      note.id = meta.id
      note.kind = kinds[vim.fn.fnamemodify(meta.path or path, ":h:t")]
      note.tags = type(meta.tags) == "table" and meta.tags or {}
      note.properties = type(meta.props) == "table" and vim.tbl_count(meta.props) or 0
      M.render(buf)
      backlinks(buf)
   end
   local args = { "meta", "--path", path }
   if saved or not config.nagi() then
      note.queued = false
      apply(saved or client.run_json(args))
   elseif not note.queued then
      -- Initial FileType and setup can both attach the same buffer in one turn.
      note.queued = true
      vim.schedule(function()
         if not note.queued or not current(buf, note) then return end
         note.queued = false
         note.cancel = client.run_json_async(args, apply)
      end)
   end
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
   api.nvim_set_hl(0, "TrackTitle", { default = true, bold = true })
   api.nvim_set_hl(0, "TrackTitleBg", { default = true, link = "Normal" })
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
   api.nvim_create_autocmd({ "BufWinEnter", "WinScrolled" }, {
      group = group, callback = function(ev) reserve_rows(ev.buf) end,
   })
   api.nvim_create_autocmd({ "BufUnload", "BufFilePost" }, {
      group = group, callback = function(ev) detach(ev.buf) end,
   })
end

return M
