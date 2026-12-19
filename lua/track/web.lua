-- The browser only talks to a loopback reader. Keep its lifetime tied to this editor.
local M = {}
local job, url

function M.stop()
   if job then
      vim.fn.jobstop(job)
      job, url = nil, nil
   end
end

local function open_browser()
   local _, err = vim.ui.open(url)
   if err then vim.notify("track web: " .. err, vim.log.levels.ERROR) end
end

function M.open(args)
   if job then
      if url then open_browser() end
      return
   end

   local options = require("track.config").options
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
            open_browser()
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
         job, url = nil, nil
         if code ~= 0 then
            vim.notify("track web: " .. (error_text ~= "" and error_text or "could not start reader"), vim.log.levels.ERROR)
         end
      end,
   })
   if job <= 0 then
      job = nil
      vim.notify("track web: could not start reader", vim.log.levels.ERROR)
   end
end

vim.api.nvim_create_autocmd("VimLeavePre", { callback = M.stop })
return M
