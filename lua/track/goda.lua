local M = {}
local bundled_binary_path = nil
local registered

-- Read-only suggestions use goda. The eventual write checks the title again.
function M.lookup(vault, title)
   local ok, result = pcall(function()
      local binary = bundled_binary_path or vim.fn.exepath(require("track.config").options.goda_bin)
      if binary == "" then error("install track-goda or set goda_bin") end
      if registered ~= binary then
         vim.fn["goda#register"]("track", binary)
         registered = binary
      end
      return vim.fn["goda#request"]("track", "lookupTitle", vault, title)
   end)
   if not ok then
      vim.notify("track: title lookup failed: " .. tostring(result), vim.log.levels.ERROR)
      return nil
   end
   return result
end

return M
