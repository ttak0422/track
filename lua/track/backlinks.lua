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

-- qf_item maps a backlink to a quickfix entry. The note title goes in `module`, which the quickfix
-- window shows in place of the filename, so the opaque epoch path (note/<epoch>.md) stays hidden while
-- `filename` still drives the jump.
local function qf_item(backlink)
   local path, err = require("track.editor_view").preferred(backlink.path)
   if not path then
      vim.notify("track: " .. tostring(err), vim.log.levels.ERROR)
      return nil
   end
   local range = backlink.range or {}
   local start = range.start or {}
   return {
      filename = path,
      module = backlink_title(backlink),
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
