-- Daily journal notes.
-- Each day maps to a stable yyyyMMdd note id, so opening the same day is idempotent.

local client = require("track.client")

local M = {}

-- open opens (creating if needed) the journal note `offset` days from today (0 = today, -1 = yesterday, 1 = tomorrow).
function M.open(offset, template)
   local args = { "journal", "--offset", tostring(offset or 0) }
   template = vim.trim(template or "")
   if template ~= "" then
      vim.list_extend(args, { "--template", template })
   end
   local data, err = client.run_json(args)
   if not data then
      vim.notify("track: " .. tostring(err), vim.log.levels.ERROR)
      return
   end
   -- A new journal note adds its date as a keyword; the LSP server picks it up on the next request.
   require("track.editor_view").open(data.path)
end

local function date_id(date)
   local y, m, d = date:match("^(%d%d%d%d)%-(%d%d)%-(%d%d)$")
   if not y then return end
   local timestamp = os.time({ year = tonumber(y), month = tonumber(m), day = tonumber(d), hour = 12 })
   if timestamp and os.date("%Y-%m-%d", timestamp) == date then return y .. m .. d end
end

-- The directory also contains year and month journals. Only existing daily
-- files belong in this picker. Never call "journal" to open a vanished entry.
function M.pick(args)
   args = args or {}
   local first = args[1] and date_id(args[1])
   local last = args[2] and date_id(args[2])
   if #args > 2 or (args[1] and not first) or (args[2] and not last) or (last and first > last) then
      return vim.notify("track: expected journals [YYYY-MM-DD [YYYY-MM-DD]] in date order", vim.log.levels.WARN)
   end
   local vault = require("track.util").vault_of(0)
   if not vault then
      local current, err = require("track.vault").current()
      if not current then return vim.notify(tostring(err), vim.log.levels.ERROR) end
      vault = current.path
   end
   local dir = vim.fs.joinpath(vault, "journal")
   local dates = {}
   for name, kind in vim.fs.dir(dir) do
      local id = name:match("^(%d%d%d%d%d%d%d%d)%.md$")
      if kind == "file" and id and (not first or id >= first) and (not last or id <= last) then
         local date = id:sub(1, 4) .. "-" .. id:sub(5, 6) .. "-" .. id:sub(7)
         if date_id(date) then table.insert(dates, date) end
      end
   end
   if #dates == 0 then return vim.notify("track: no daily journals in this range") end
   table.sort(dates, function(a, b) return a > b end)
   vim.ui.select(dates, { prompt = "Daily journal" }, function(date)
      if not date then return end
      local path = vim.fs.joinpath(dir, date_id(date) .. ".md")
      local stat = vim.uv.fs_lstat(path)
      if not stat or stat.type ~= "file" then
         return vim.notify("track: journal is no longer available", vim.log.levels.WARN)
      end
      require("track.editor_view").open(path)
   end)
end

return M
