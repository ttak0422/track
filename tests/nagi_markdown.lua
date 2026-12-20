-- Exercise the plugin with and without Nagi, using an isolated vault and real LSP.
local api = vim.api
local root = vim.fn.tempname()
vim.env.TRACK_VAULT, vim.env.TRACK_CONFIG = root, root .. ".yaml"
vim.env.TRACK_CACHE_DIR = root .. "-cache"
local config = require("track.config")
local client = require("track.client")
local function run(args)
   local result, err = client.run_json(args)
   assert(result, err)
   return result
end

local ok, err = pcall(function()
   run({ "init" })
   local body = "Start\n- [ ] Standard\n- [x] Done\n- [/] Working\n> [!TIP]\n> Hint\n[[Source|Label]]"
   local page = run({ "new", "--kind", "page", "--title", "Page", "--body", body })
   local record = run({ "new", "--kind", "record", "--title", "Source", "--body", body })
   local highlights = vim.treesitter.query.get("markdown", "highlights")
   vim.g.nagi, _G.nagi = true, {}
   assert(not config.nagi(), "a partial runtime must not take over Markdown")
   function nagi.tag_chunk(opts)
      return { opts.text, "Comment" }, function() end
   end
   require("track").setup({ watch_interval_ms = 0 })
   assert(config.nagi() == _G.nagi)
   assert(vim.treesitter.query.get("markdown", "highlights") == highlights)

   local function open(path)
      vim.cmd.edit(vim.fn.fnameescape(path))
      vim.bo.filetype = "markdown"
      local buf = api.nvim_get_current_buf()
      assert(vim.wait(5000, function() return require("track.lsp").client(buf) ~= nil end))
      api.nvim_exec_autocmds("CursorMoved", { buffer = buf })
      return buf
   end
   local function marks(buf, row, key, value)
      local ns = api.nvim_get_namespaces().track_lsp_links
      for _, m in ipairs(api.nvim_buf_get_extmarks(buf, ns, { row, 0 }, { row, -1 }, { details = true })) do
         if m[4][key] == value then return true end
      end
      return false
   end
   local buf = open(page.path)
   local win = api.nvim_get_current_win()
   vim.wo.conceallevel, vim.wo.concealcursor, vim.wo.wrap = 1, "c", false
   vim.cmd.vsplit()
   open(record.path)
   api.nvim_set_current_win(win)
   assert(vim.wo.conceallevel == 1 and vim.wo.concealcursor == "c" and not vim.wo.wrap)
   assert(not marks(buf, 1, "conceal", "☐") and not marks(buf, 2, "conceal", "☑"))
   assert(not marks(buf, 4, "hl_group", "TrackCalloutTip"))
   assert(not marks(buf, 3, "conceal", "◐") and marks(buf, 6, "conceal", ""))
   assert(not vim.bo.modified)

   config.setup({ nagi = false })
   assert(not config.nagi())
   api.nvim_exec_autocmds("BufWinEnter", { buffer = buf })
   api.nvim_exec_autocmds("CursorMoved", { buffer = buf })
   assert(vim.wo.conceallevel == 2 and vim.wo.concealcursor == "nvc")
   assert(not marks(buf, 1, "conceal", "☐") and marks(buf, 4, "hl_group", "TrackCalloutTip"))
   assert(not marks(buf, 3, "conceal", "◐"), "legacy checkbox states should be plain Markdown")
   vim.g.nagi, _G.nagi = nil, nil
   config.setup({ nagi = true })
   assert(not config.nagi())
end)
for _, client in ipairs(vim.lsp.get_clients({ name = "track-lsp" })) do client:stop(true) end
vim.fn.delete(root, "rf")
vim.fn.delete(root .. "-cache", "rf")
assert(ok, err)
print("Track and Nagi Markdown ownership OK")
