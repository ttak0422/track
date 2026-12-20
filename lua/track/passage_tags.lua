-- Show a count at the end of each line where an open discussion starts.
-- Comments and revision checks remain owned by the CLI.
local api = vim.api
local client = require("track.client")
local config = require("track.config")
local util = require("track.util")
local M = {}
local views = {}
local ns = api.nvim_create_namespace("track_passage_counts")

-- The saved byte range disambiguates repeated text only in the original
-- version. After edits, require exactly one match with the saved context.
local function locate(raw, etag, p)
   if etag == p.etag then
      if raw:sub(p.start + 1, p["end"]) == p.quote then return p.start + 1 end
      return
   end
   local context = p.before .. p.quote .. p.after
   local pos = raw:find(context, 1, true)
   if pos and not raw:find(context, pos + 1, true) then return pos + #p.before end
end

local function by_line(buf, raw, threads)
   local lines = {}
   local etag = vim.fn.sha256(raw):sub(1, 32)
   api.nvim_buf_call(buf, function()
      for _, thread in ipairs(threads) do
         local pos = locate(raw, etag, thread.passage)
         if pos then
            local line = vim.fn.byte2line(pos)
            if line > 0 then
               lines[line] = lines[line] or {}
               table.insert(lines[line], thread)
            end
         end
      end
   end)
   return lines
end

-- An explicit read or write has returned a newer complete snapshot. Discard
-- any in-flight background read, including one started by the same :write.
function M.update(buf, state)
   if views[buf] then views[buf](state) end
end

function M.attach(buf, bytes, show)
   if views[buf] then return end
   local function source()
      if not api.nvim_buf_is_loaded(buf)
         or vim.bo[buf].buftype ~= "" or vim.b[buf].track_editor_conflict then return end
      local root = util.vault_of(buf)
      local path = util.canonical_path(buf)
      if root and path:sub(#root + 1):match("^[^/]+/%d+%.md$") then return path end
   end
   if not source() then return end

   local snapshot, cancel, tick, queued
   local remove = {}
   local function clear()
      if api.nvim_buf_is_loaded(buf) then api.nvim_buf_clear_namespace(buf, ns, 0, -1) end
      for _, release in ipairs(remove) do release() end
      remove = {}
   end
   local function render()
      clear()
      if not snapshot or source() ~= snapshot.path then return end
      tick = api.nvim_buf_get_changedtick(buf)
      local current, version = snapshot, tick
      local gui = config.nagi()
      for line, threads in pairs(by_line(buf, bytes(buf), snapshot.threads)) do
         local row = line - 1
         local label = #threads == 1 and "1 thread" or (#threads .. " threads")
         local release
         if gui and type(gui.tag) == "function" then
            local text = api.nvim_buf_get_lines(buf, row, line, false)[1]
            local ok, result = pcall(gui.tag, buf, row, #text, {
               text = label, radius = 9, virt_text_pos = "eol",
               on_click = function()
                  if current == snapshot and source() == current.path and api.nvim_buf_get_changedtick(buf) == version then
                     show(buf, current.revision, threads, "line")
                  end
               end,
            })
            if ok then release = result end
         end
         if release then
            remove[#remove + 1] = release
         else
            api.nvim_buf_set_extmark(buf, ns, row, 0, {
               virt_text = { { "  " .. label, "Comment" } }, virt_text_pos = "eol",
            })
         end
      end
   end
   local function update(state)
      if cancel then cancel(); cancel = nil end
      queued = false
      snapshot = nil
      if state and vim.islist(state.threads) then
         -- Legacy rendered offsets are not source bytes.
         local open = vim.tbl_filter(function(t) return not t.resolved and t.passage.start end, state.threads)
         local path = #open > 0 and source()
         if path then snapshot = { path = path, revision = state.revision, threads = open } end
      end
      render()
   end
   views[buf] = update

   local function refresh()
      if queued then return end
      update(nil)
      -- FileType, BufReadPost and BufEnter can arrive in one turn.
      queued = true
      vim.schedule(function()
         if not queued then return end
         queued = false
         local path = source()
         if not path then return end
         cancel = client.run_json_async({ "comment", "list", "--path", api.nvim_buf_get_name(buf) }, function(state)
            cancel = nil
            if source() == path then update(state) end
         end)
      end)
   end
   local function on(events, callback)
      api.nvim_create_autocmd(events, { buffer = buf, callback = callback })
   end
   on({ "BufEnter", "BufReadPost", "BufWritePost", "BufFilePost" }, refresh)
   on({ "TextChanged", "TextChangedI", "TextChangedP", "InsertLeave" }, function()
      local changed = api.nvim_buf_get_changedtick(buf)
      if not snapshot or changed == tick then return end
      clear()
      vim.defer_fn(function()
         if snapshot and changed ~= tick and api.nvim_buf_get_changedtick(buf) == changed then render() end
      end, config.options.debounce_ms)
   end)
   on({ "BufUnload", "BufWipeout" }, function(ev)
      update(nil)
      if ev.event == "BufWipeout" then views[buf] = nil end
   end)
   refresh()
end

return M
