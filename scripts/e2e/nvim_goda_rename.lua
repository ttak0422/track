-- Run with the project plugin, goda.vim and matching Track binaries available.
local base = vim.fn.tempname()
vim.env.TRACK_VAULT = base .. "/保管庫"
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
local other = cli("new", "--title", "Existing", "--body", "[[設計]]")
local pending = cli("new", "--title", "Pending", "--body", "[[設計]]")
local source = cli("new", "--title", "Open source", "--body", "日本語 [[設計##Paths|概要]]")
local closed = cli("new", "--title", "Closed source", "--body", "[[設計]]")
vim.cmd.edit(vim.fn.fnameescape(source.path))
vim.bo.filetype = "markdown"
local buf = vim.api.nvim_get_current_buf()
assert(vim.wait(10000, function()
   local client = vim.lsp.get_clients({ name = "track-lsp", bufnr = buf })[1]
   return client and client.initialized
end), "track-lsp did not attach")

local function open_note(path)
   vim.cmd.edit(vim.fn.fnameescape(path))
   vim.bo.filetype = "markdown"
   local opened = vim.api.nvim_get_current_buf()
   assert(vim.wait(3000, function()
      return vim.lsp.get_clients({ name = "track-lsp", bufnr = buf })[1].attached_buffers[opened]
   end))
   return opened
end
local target_buf = open_note(target.path)
local pending_buf = open_note(pending.path)
local changed_buf = open_note(other.path)
vim.api.nvim_set_current_buf(buf)
local function displayed_title(note_buf)
   local ns = vim.api.nvim_get_namespaces().track_title
   local marks = vim.api.nvim_buf_get_extmarks(note_buf, ns, 0, -1, { details = true })
   return marks[1][4].virt_lines[1][1][1]
end
assert(displayed_title(target_buf) == "設計")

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
local notify, warning = vim.notify, nil
vim.notify = function(message, level)
   if level == vim.log.levels.WARN and message:find(other.path, 1, true) then warning = message end
   notify(message, level)
end
vim.ui.input = function(opts, cb)
   table.insert(defaults, opts.default)
   if #defaults == 1 then return cb("Existing") end
   vim.api.nvim_buf_set_lines(pending_buf, 0, 0, false, { "unsaved prefix" })
   cb("保存設計")
   -- The request has been sent, but its callback has not run yet.
   vim.api.nvim_buf_set_lines(changed_buf, 0, 0, false, { "concurrent edit" })
end
vim.cmd("Track rename")
assert(vim.wait(10000, function()
   return vim.api.nvim_buf_get_lines(buf, 0, 1, false)[1]:find("保存設計", 1, true) ~= nil
end), "open reference did not change")
vim.notify = notify
assert(warning, "missing warning for changed buffer")
assert(displayed_title(target_buf) == "保存設計")
assert(vim.deep_equal(vim.api.nvim_buf_get_lines(pending_buf, 0, -1, false), { "unsaved prefix", "[[保存設計]]" }))
assert(vim.deep_equal(vim.api.nvim_buf_get_lines(changed_buf, 0, -1, false), { "concurrent edit", "[[設計]]" }))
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
-- Renaming the current note with no backlinks returns no workspace edit.
answers({ "Renamed source" })
vim.cmd("Track rename")
assert(vim.wait(10000, function() return displayed_title(buf) == "Renamed source" end))
assert(resolved("Renamed source") == source.id)
answers({ "別の文書" })
vim.cmd("Track new Existing")
assert(resolved("別の文書") and resolved("Existing") == other.id)
vim.cmd("qa!")
