-- Both views share the loopback reader started by this editor.
local api = vim.api
local config = require("track.config")
local M = {}
local job, url, split
local waiting = {}

local function reset()
   local buf = split
   job, url, split, waiting = nil, nil, nil, {}
   if buf and api.nvim_buf_is_valid(buf) then
      local ok, err = pcall(api.nvim_buf_delete, buf, {})
      if not ok then vim.notify("track webStop: " .. tostring(err), vim.log.levels.ERROR) end
   end
end

function M.stop()
   if job then
      vim.fn.jobstop(job)
      reset()
   end
end

local function show_split(web)
   if split and api.nvim_buf_is_valid(split) then
      if vim.fn.bufwinid(split) == -1 then
         api.nvim_open_win(split, true, { split = "right" })
      end
      web.reload(split)
      return
   end
   split = web.open(url)
   api.nvim_create_autocmd({ "BufDelete", "BufWipeout" }, {
      buffer = split, once = true, callback = function() split = nil end,
   })
end

-- A second command can arrive while the CLI is building its first snapshot.
local function show(starting)
   local requests = waiting
   waiting = {}
   if requests.browser then
      local _, err = vim.ui.open(url)
      if err then vim.notify("track web: " .. err, vim.log.levels.ERROR) end
   end
   if requests.web then
      local ok, err = pcall(show_split, requests.web)
      if not ok then
         if starting and not requests.browser then M.stop() end
         vim.notify("track webSplit: " .. tostring(err), vim.log.levels.ERROR)
      end
   end
end

local function start(args)
   local options = config.options
   local cmd = { require("track.client").bin(), "web", "--addr", options.web_addr }
   vim.list_extend(cmd, args or {})
   local pending, error_text = "", ""
   local function receive(id, data)
      if id ~= job or url then return end
      pending = pending .. table.concat(data, "\n")
      while pending:find("\n") do
         local line
         line, pending = pending:match("^([^\n]*)\n(.*)$")
         url = line:match("^track web: (http://%S+)$")
         if url then
            show(true)
            return
         end
         error_text = line
      end
   end
   job = vim.fn.jobstart(cmd, {
      env = { TRACK_VAULT = options.vault_dir },
      on_stderr = receive,
      on_stdout = receive,
      on_exit = function(id, code)
         if id ~= job then return end
         reset()
         if code ~= 0 then
            vim.notify("track web: " .. (error_text ~= "" and error_text or "could not start reader"), vim.log.levels.ERROR)
         end
      end,
   })
end

function M.open(args, in_split)
   if in_split then
      local nagi = config.nagi()
      local web = nagi and nagi.web
      if type(web) ~= "table" or type(web.open) ~= "function" or type(web.reload) ~= "function" then
         vim.notify(":Track webSplit requires Nagi Web support. Use :Track web in a browser.", vim.log.levels.ERROR)
         return
      end
      waiting.web = web
   else
      waiting.browser = true
   end
   if url then return show() end
   if job then return end

   local ok, err = pcall(start, args)
   if not ok or job <= 0 then
      reset()
      vim.notify("track web: " .. tostring(err or "could not start reader"), vim.log.levels.ERROR)
   end
end

api.nvim_create_autocmd("VimLeavePre", { callback = M.stop })
return M
