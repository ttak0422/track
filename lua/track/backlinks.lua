-- Backlinks for the current note.

local M = {}

-- Only the Track server understands this custom request. The note may be in another split.
function M.for_buffer(buf, cb)
   local server = require("track.lsp").client(buf)
   if not server then return false end
   return server:request("track/backlinks", { textDocument = { uri = vim.uri_from_bufnr(buf) } }, cb, buf)
end

-- request fetches the backlinks of the current buffer's note via the LSP server and hands the raw
-- result list to cb. Both the quickfix and Telescope presentations build on this so they stay in sync.
function M.request(cb)
   local buf = vim.api.nvim_get_current_buf()
   local sent = M.for_buffer(buf, function(err, result)
      if err then
         vim.notify("track: " .. tostring(err.message or err), vim.log.levels.ERROR)
         return
      end
      cb(result or {})
   end)
   if not sent then vim.notify("track: LSP is not ready", vim.log.levels.WARN) end
end

local function backlink_title(backlink)
   return backlink.title or ("#" .. tostring(backlink.note_id or "?"))
end

-- Use the actual filename in the view so Quickfix follows a renamed buffer.
-- Only numeric mode needs a separate title in the module column.
local function qf_item(backlink)
   -- The LSP resolves these together. Avoid spawning one CLI per result.
   local path = backlink.path
   local range = backlink.range or {}
   local start = range.start or {}
   return {
      filename = path,
      module = not require("track.editor_view").enabled() and backlink_title(backlink) or nil,
      lnum = (start.line or 0) + 1,
      col = (start.character or 0) + 1,
      text = backlink.preview or "",
   }
end

function M.show()
   M.request(function(result)
      local items = {}
      for _, backlink in ipairs(result) do
         items[#items + 1] = qf_item(backlink)
      end
      if #items == 0 then
         vim.notify("track: no backlinks", vim.log.levels.INFO)
         return
      end
      vim.fn.setqflist({}, " ", { title = "track backlinks", items = items })
      vim.cmd.copen()
   end)
end

return M
