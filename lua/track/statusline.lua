-- No UI, subprocesses, filesystem reads or LSP requests in a redraw.
local api = vim.api
local M = {}

function M.get(buf)
   if not buf or buf == 0 then buf = api.nvim_get_current_buf() end
   local data = require("track.title").metadata(buf)
   if not data then return nil end
   local tick = api.nvim_buf_get_changedtick(buf)
   local count = vim.b[buf].track_word_count
   if not count or count.tick ~= tick then
      local words = api.nvim_buf_call(buf, function() return vim.fn.wordcount().words end)
      count = { tick = tick, words = words }
      vim.b[buf].track_word_count = count
   end
   data.words = count.words
   return data
end

return M
