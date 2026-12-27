-- Exercise both command surfaces with the real picker and a private v1 vault.
local root = vim.fn.tempname()
vim.fn.mkdir(root, "p")
vim.env.TRACK_VAULT, vim.env.TRACK_CONFIG = root .. "/vault", root .. "/config.yml"
vim.env.TRACK_CACHE_DIR, vim.env.TRACK_EDITOR_VIEW = root .. "/cache", root .. "/editor"
vim.fn.writefile({}, vim.env.TRACK_CONFIG)
local client = require("track.client")
local state = require("telescope.actions.state")
local actions = require("telescope.actions")

local function run(...)
   local data, err = client.run_json({ ... })
   assert(data, err)
   return data
end

local function results(query, path)
   local prompt = vim.api.nvim_get_current_buf()
   local picker = assert(state.get_current_picker(prompt))
   assert(vim.wait(5000, function()
      return picker.finder:can_select(query) and picker.manager
         and picker.manager:num_results() == (path and 1 or 0)
         and (not path or picker.finder:owns(state.get_selected_entry()))
   end, 10), "unexpected results for " .. query)
   assert(not picker.finder.summary, "excluded documents reported as extra hits")
   if path then assert(state.get_selected_entry().value.path == path, "wrong kind for " .. query) end
   return prompt
end

local function test()
   run("init")
   local body = "shared 検索語 #work"
   local journal = run("journal", "--body", body)
   local page = run("new", "--title", "Shared page", "--body", body)
   local record = run("new", "--kind", "record", "--title", "Shared", "--body", body)
   -- The record would outrank the page on an exact title match.
   require("track.telescope").search_title({ query = "Shared", limit = 1 })
   actions.close(results("Shared", page.path))
   vim.cmd("Track search_title #work")
   actions.close(results("#work", page.path))
   vim.cmd("Track search_body 検索")
   actions.close(results("検索", page.path))
   vim.cmd("Track search_title --kind record Shared")
   actions.close(results("Shared", record.path))
   vim.cmd("Telescope track search_body kind=record query=検")
   actions.close(results("検", record.path))
   vim.cmd("Track search_body --kind journal shared")
   actions.close(results("shared", journal.path))

   local initial = vim.api.nvim_get_current_buf()
   vim.cmd("Track search_body --kind record absent")
   local prompt = results("absent")
   actions.select_default(prompt)
   assert(vim.api.nvim_get_current_buf() == prompt and not run("resolve", "absent").found)
   actions.close(prompt)
   -- With no visible match, an exact title can still be occupied by a hidden record.
   local hidden = run("new", "--kind", "record", "--title", "Evidence", "--body", "private")
   vim.cmd("Track search_title Evidence")
   actions.select_default(results("Evidence"))
   assert(vim.api.nvim_get_current_buf() == initial and run("resolve", "Evidence").path == hidden.path)
   vim.cmd("Track search_body Shared page")
   actions.select_default(results("Shared page"))
   assert(vim.uv.fs_realpath(vim.api.nvim_buf_get_name(0)) == page.path, "exact page was not reused")
   vim.cmd("Track search_title Fresh")
   actions.select_default(results("Fresh"))
   local fresh = run("resolve", "Fresh")
   assert(fresh.path:match("/page/") and vim.uv.fs_realpath(vim.api.nvim_buf_get_name(0)) == fresh.path)
end

local ok, err = xpcall(test, debug.traceback)
vim.fn.delete(root, "rf")
if not ok then
   print(err)
   vim.cmd("cquit 1")
end
print("track-e2e: PASS telescope document kinds")
vim.cmd("qa!")
