-- track.nvim - Neovim frontend for the `track` note CLI.

local config = require("track.config")
local client = require("track.client")

local M = {}

function M.dump(...)
   return client.run({ "dump", ... })
end

function M.setup(opts)
   config.setup(opts)
   require("track.editor_view").setup()
   require("track.recent").setup()
   require("track.lsp").setup()
   require("track.include").setup()
   require("track.title").setup()
   require("track.watch").setup()
   require("track.commands").setup()
end

return M
