-- Creation order belongs to the vault. Visits belong to this Neovim profile.
local api, uv = vim.api, vim.uv
local client = require("track.client")
local editor = require("track.editor_view")
local util = require("track.util")
local M = {}

local limit = 100
-- Keep private visits separate, even if 'shada' is enabled again later.
local pending, private = {}, {}
local scheduled, cancel

local function persistent()
   return vim.o.shadafile ~= "NONE" and vim.o.shada ~= ""
end

-- Keep IDs as decimal strings so even a manually assigned int64 round-trips
-- through Lua. One malformed line must not break the entire --id request.
local function valid_id(id)
   return id:match("^[1-9]%d*$") and (#id < 19 or (#id == 19 and id <= "9223372036854775807"))
end

-- Store only IDs. Read the previous list at flush time so two editors taking
-- turns in a vault do not replace each other's history with startup snapshots.
local function history(vault)
   if not persistent() then return private[vault] or {} end
   local ids = vim.list_slice(pending[vault] or {})
   local path = vim.fs.joinpath(vim.fn.stdpath("state"), "track", "recent", vim.fn.sha256(vault))
   local stat, _, reason = uv.fs_lstat(path)
   if reason == "ENOENT" then return ids, path end
   local ok, lines
   if stat and stat.type == "file" then ok, lines = pcall(vim.fn.readfile, path, "", limit) end
   if not ok then
      vim.notify_once("track: cannot read note history, using session visits", vim.log.levels.WARN)
      return ids
   end
   local seen = {}
   for _, id in ipairs(ids) do seen[id] = true end
   for _, id in ipairs(lines) do
      if #ids == limit then break end
      if not seen[id] and valid_id(id) then
         ids[#ids + 1], seen[id] = id, true
      end
   end
   return ids, path, lines
end

local function save(path, ids, previous)
   if vim.deep_equal(ids, previous) then return true end
   vim.fn.mkdir(vim.fs.dirname(path), "p", 448)
   local fd, tmp = uv.fs_mkstemp(path .. ".XXXXXX")
   if not fd then return false end
   local text = table.concat(ids, "\n") .. "\n"
   local written = uv.fs_write(fd, text, 0)
   local closed = uv.fs_close(fd)
   if written == #text and closed and uv.fs_rename(tmp, path) then return true end
   uv.fs_unlink(tmp)
   return false
end

local function flush()
   scheduled = false
   for vault in pairs(pending) do
      local ids, path, previous = history(vault)
      if path then
         local ok, saved = pcall(save, path, ids, previous)
         if ok and saved then
            pending[vault] = nil
         else
            vim.notify_once("track: cannot save note history, keeping visits in memory", vim.log.levels.WARN)
         end
      end
   end
end

-- BufEnter covers direct edits, link jumps and returning to an existing
-- buffer. Reading a file for a preview or updating an alias is not a visit.
local function remember(buf)
   if api.nvim_get_current_buf() ~= buf or vim.bo[buf].buftype ~= "" or not vim.bo[buf].buflisted
      or vim.wo.previewwindow or vim.b[buf].track_editor_conflict then return end
   local path = util.canonical_path(buf)
   local vault, id = path:match("^(.*)/[^/]+/(%d+)%.md$")
   if not vault or not valid_id(id) or util.vault_of(buf) ~= vault .. "/" then return end
   local stat = uv.fs_stat(path)
   if not stat or stat.type ~= "file" then return end
   local visits = persistent() and pending or private
   local ids = visits[vault] or {}
   for i, old in ipairs(ids) do
      if old == id then table.remove(ids, i); break end
   end
   table.insert(ids, 1, id)
   ids[limit + 1] = nil
   visits[vault] = ids
   if visits == pending and not scheduled then
      scheduled = true
      vim.schedule(flush)
   end
end

function M.setup()
   local group = api.nvim_create_augroup("track_recent", { clear = true })
   api.nvim_create_autocmd("BufEnter", {
      group = group, pattern = "*.md", callback = function(ev) remember(ev.buf) end,
   })
   api.nvim_create_autocmd("VimLeavePre", { group = group, callback = flush })
   remember(api.nvim_get_current_buf())
end

function M.request(order, callback)
   if cancel then cancel(); cancel = nil end
   local buf, win = api.nvim_get_current_buf(), api.nvim_get_current_win()
   local vault = editor.canonical_path(util.vault_of(buf) or vim.env.TRACK_VAULT)
   local label = "recently " .. order .. " notes"
   local function empty()
      vim.notify("track: no " .. label, vim.log.levels.INFO)
   end
   local args = { "notes", "--sort", "created", "--limit", tostring(limit) }
   if order == "opened" then
      local ids = history(vault)
      if #ids == 0 then return empty() end
      args = { "notes", "--id", table.concat(ids, ",") }
   end

   cancel = client.run_json_async(args, function(data, err)
      cancel = nil
      if win ~= api.nvim_get_current_win() or buf ~= api.nvim_get_current_buf() then return end
      if type(data) ~= "table" or not vim.islist(data.notes) then
         return vim.notify(err or "track: invalid note listing", vim.log.levels.ERROR)
      end
      local blocked, notes = {}, {}
      local partial = type(data.read_state) == "table" and data.read_state.partial
      if partial then
         for _, issue in ipairs(data.read_state.issues or {}) do
            if issue.note_id then blocked[issue.note_id] = true end
         end
      end
      for _, note in ipairs(data.notes) do
         if type(note) ~= "table" or type(note.path) ~= "string" or note.path == ""
            or type(note.note_id) ~= "number" or type(note.title) ~= "string" then
            return vim.notify("track: invalid note in listing", vim.log.levels.ERROR)
         end
         -- The CLI just checked the vault. Avoid another synchronous file
         -- lookup per row. Recheck a selected path before opening it.
         if not blocked[note.note_id] then
            note.title = vim.trim(note.title):gsub("%c", " ")
            if note.title == "" then note.title = "#" .. tostring(note.note_id) end
            notes[#notes + 1] = note
         end
      end
      if partial then
         vim.notify("track: incomplete list of " .. label .. ". Check the vault with track doctor.", vim.log.levels.WARN)
      end
      if #notes > 0 then
         callback(notes, "Track " .. label)
      elseif not partial then
         empty()
      end
   end, { TRACK_VAULT = vault })
end

function M.show(order)
   M.request(order, function(notes, title)
      vim.ui.select(notes, { prompt = title, format_item = function(note) return note.title end }, function(note)
         if note and editor.available(note.path) then editor.open(note.path) end
      end)
   end)
end

return M
