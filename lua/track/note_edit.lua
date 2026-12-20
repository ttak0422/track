-- A prompt or clipboard provider may finish after an edit, rename, or unload.
-- Never apply a saved text range to a different revision of the note.
local api = vim.api
local view = require("track.editor_view")
local M = {}

function M.check(source)
   local buf = source.buf
   if not api.nvim_buf_is_loaded(buf) or api.nvim_buf_get_name(buf) ~= source.path
      or api.nvim_buf_get_changedtick(buf) ~= source.tick then
      return nil, "source changed, please retry"
   end
   if not vim.bo[buf].modifiable or vim.bo[buf].readonly then
      return nil, "source is read-only"
   end
   return view.validate(buf)
end

function M.capture()
   local buf = api.nvim_get_current_buf()
   local vault = require("track.util").vault_of(buf)
   if not vault or not view.current_source() then
      return nil, "open a Track note first"
   end
   local source = { buf = buf, vault = vault, path = api.nvim_buf_get_name(buf), tick = api.nvim_buf_get_changedtick(buf) }
   local ok, err = M.check(source)
   if not ok then return nil, err end
   return source
end

return M
