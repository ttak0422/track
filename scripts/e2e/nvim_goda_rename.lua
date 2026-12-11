-- Run with the project plugin, goda.vim and matching Track binaries available.
local base = vim.fn.tempname()
vim.env.TRACK_VAULT = base .. "/vault"
vim.env.TRACK_CACHE_DIR = base .. "/cache"
vim.env.TRACK_CONFIG = base .. "/config.yml"
vim.env.TRACK_EDITOR_VIEW = nil
vim.fn.mkdir(base, "p")
vim.fn.writefile({ "cache_dir: " .. base .. "/cache" }, vim.env.TRACK_CONFIG)
vim.opt.hidden = true
require("track").setup({ vault_dir = vim.env.TRACK_VAULT })
local function cli(...)
   local result, err = require("track.client").run_json({ ... })
   assert(result, err)
   return result
end

cli("init")
local target = cli("new", "--title", "設計", "--body", "## Paths")
local other = cli("new", "--title", "Existing")
local source = cli("new", "--title", "Open source", "--body", "日本語 [[設計##Paths|概要]]")
local closed = cli("new", "--title", "Closed source", "--body", "[[設計]]")
vim.cmd.edit(vim.fn.fnameescape(source.path))
vim.bo.filetype = "markdown"
local buf = vim.api.nvim_get_current_buf()
assert(vim.wait(10000, function()
   local client = vim.lsp.get_clients({ name = "track-lsp", bufnr = buf })[1]
   return client and client.initialized
end), "track-lsp did not attach")

local function resolved(title)
   return cli("resolve", "--term", title).note_id
end
vim.api.nvim_buf_set_lines(buf, 1, -1, false, { "unsaved text" })
vim.api.nvim_win_set_cursor(0, { 1, #"日本語 [[" })
local defaults = {}
local function answers(list)
   vim.ui.input = function(opts, cb)
      table.insert(defaults, opts.default)
      cb(table.remove(list, 1))
   end
end
answers({ "Existing", "保存設計" })
vim.cmd("Track rename")
assert(vim.wait(10000, function()
   return vim.api.nvim_buf_get_lines(buf, 0, 1, false)[1]:find("保存設計", 1, true) ~= nil
end), "open reference did not change")
assert(defaults[1] == "設計" and defaults[2] == "Existing", vim.inspect(defaults))
assert(resolved("保存設計") == target.id and resolved("Existing") == other.id)
assert(vim.api.nvim_buf_get_lines(buf, 0, 1, false)[1] == "日本語 [[保存設計##Paths|概要]]")
assert(vim.api.nvim_buf_get_lines(buf, 1, 2, false)[1] == "unsaved text" and vim.bo[buf].modified)
assert(vim.fn.readfile(source.path)[1] == "日本語 [[設計##Paths|概要]]")
assert(vim.fn.readfile(closed.path)[1] == "[[保存設計]]")
assert(vim.fn["goda#is_running"]("track") ~= 0)
vim.cmd.undo()
assert(vim.api.nvim_buf_get_lines(buf, 0, 1, false)[1] == "日本語 [[設計##Paths|概要]]")
assert(resolved("保存設計") == target.id)
vim.cmd.redo()
vim.cmd.write()
vim.cmd("edit!")
assert(vim.api.nvim_buf_get_lines(buf, 0, -1, false)[2] == "unsaved text")
assert(vim.api.nvim_buf_get_lines(buf, 0, 1, false)[1] == "日本語 [[保存設計##Paths|概要]]")

-- A cancelled prompt leaves this note intact. A distinct creation retries the taken title.
vim.api.nvim_win_set_cursor(0, { 2, 0 })
local prompts = #defaults
answers({})
vim.cmd("Track rename")
assert(vim.wait(3000, function() return #defaults > prompts end))
assert(defaults[#defaults] == "Open source" and resolved("Open source") == source.id)
answers({ "別の文書" })
vim.cmd("Track new Existing")
assert(resolved("別の文書") and resolved("Existing") == other.id)
vim.cmd("qa!")
