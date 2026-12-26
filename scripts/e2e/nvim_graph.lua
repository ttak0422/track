-- Run with nix run .#test-nvim -- --headless -u NONE -i NONE -n -l scripts/e2e/nvim_graph.lua
-- Or use TRACK_TEST_BIN=/path/to/track with a local Neovim and this checkout.
if vim.env.TRACK_TEST_BIN then vim.opt.rtp:prepend(vim.fn.getcwd()) end
local api = vim.api
local root = vim.fn.tempname()
vim.fn.mkdir(root, "p")
root = assert(vim.uv.fs_realpath(root))
vim.env.TRACK_CONFIG = root .. "/config.yml"
vim.env.TRACK_VAULT = root .. "/vault"
vim.env.TRACK_EDITOR_VIEW = root .. "/editor"
vim.env.TRACK_CACHE_DIR = root .. "/cache"
vim.fn.writefile({ "cache_dir: " .. root .. "/cache" }, vim.env.TRACK_CONFIG)
require("track.config").setup({ vault_dir = vim.env.TRACK_VAULT })
require("track.commands").setup()
local client = require("track.client")
if vim.env.TRACK_TEST_BIN then client.bin = function() return vim.env.TRACK_TEST_BIN end end
local editor = require("track.editor_view")

local function run(...)
   local data, err = client.run_json({ ... })
   return assert(data, err)
end

local function text(buf)
   return table.concat(api.nvim_buf_get_lines(buf, 0, -1, false), "\n")
end

local function keys(keys)
   api.nvim_feedkeys(vim.keycode(keys), "x", false)
end

local function wait_for_graph(title)
   local map
   assert(vim.wait(5000, function()
      for _, win in ipairs(api.nvim_list_wins()) do
         local buf = api.nvim_win_get_buf(win)
         if api.nvim_buf_get_name(buf) == "track://graph/map" then
            local config = api.nvim_win_get_config(win)
            if config.title and config.title[1][1]:find("· " .. title .. " ", 1, true) then
               assert(config.relative == "editor" and not config.focusable)
               map = buf
               return true
            end
         end
      end
   end), "did not see graph for " .. title .. ": " .. vim.v.errmsg)
   return map
end

local function test()
   run("init")
   local note = run("new", "--title", "Go", "--body", "[[Go]] [[Beta]] [[日本語]]")
   local beta = run("new", "--title", "Beta", "--kind", "record", "--body", "[[Go]] [[日本語]]")
   run("new", "--title", "Alpha", "--body", "[[Go]]")
   run("new", "--title", "日本語")
   local isolated = run("new", "--title", "Unlinked")
   run("reindex", "--full")

   local source = assert(editor.open(note.path))
   local origin = api.nvim_get_current_win()
   assert(api.nvim_buf_get_name(source) ~= note.path, "expected a readable editor path")
   api.nvim_buf_set_lines(source, -1, -1, false, { "Unsaved text" })
   api.nvim_win_set_cursor(origin, { 2, 3 })
   local before = text(source)
   vim.cmd("Track graph")
   local list = api.nvim_get_current_buf()
   assert(api.nvim_buf_get_name(list) == "track://graph")
   assert(api.nvim_win_get_config(0).relative == "editor")
   local map = wait_for_graph("Go")
   assert(not vim.bo[list].modifiable and not vim.bo[map].modifiable)
   assert(text(list) == " ← Alpha\n ↔ Beta\n → 日本語", text(list))
   local first = text(map)
   assert(first:find("◆") and first:find("●") and vim.fn.match(first, "[⠁-⣿]") >= 0, first)

   -- Headless :luafile does not return to the main loop between commands.
   -- Fire the event that normal motion and / search trigger interactively.
   keys("j")
   api.nvim_exec_autocmds("CursorMoved", { buffer = list })
   assert(api.nvim_get_current_line():find("Beta") and text(map) ~= first)
   assert(text(map):find("◉"), "the selected neighbor's other link is missing")
   keys("c")
   wait_for_graph("Beta")
   assert(api.nvim_get_current_line():find("Go"))
   keys("h")
   wait_for_graph("Go")
   assert(api.nvim_get_current_line():find("Beta"))

   keys("q")
   assert(not api.nvim_buf_is_valid(list) and not api.nvim_buf_is_valid(map))
   assert(api.nvim_get_current_win() == origin and api.nvim_get_current_buf() == source)
   assert(text(source) == before and vim.bo[source].modified)
   assert(vim.deep_equal(api.nvim_win_get_cursor(origin), { 2, 3 }))

   vim.cmd("Track graph")
   wait_for_graph("Go")
   keys("/Beta<CR><CR>")
   assert(api.nvim_get_current_win() == origin)
   assert(editor.canonical_path(api.nvim_buf_get_name(0)) == beta.path)
   assert(api.nvim_buf_get_name(0) ~= beta.path and text(source) == before)

   editor.open(isolated.path)
   vim.cmd("Track graph")
   wait_for_graph("Unlinked")
   assert(text(0):find("No linked notes"))
   keys("<CR><Esc>")
   assert(editor.canonical_path(api.nvim_buf_get_name(0)) == isolated.path)

   local pending, cancelled, requests = nil, false, 0
   local async = client.run_json_async
   client.run_json_async = function(args, callback, env)
      if args[1] ~= "graph" then return async(args, callback, env) end
      requests = requests + 1
      pending = callback
      return function() cancelled = true end
   end

   -- All titles remain searchable even if only a page of dots fits.
   local graph = { center_id = 1, nodes = { { note_id = 1, title = "Hub" } }, edges = {} }
   for i = 1, 96 do
      graph.nodes[i + 1] = { note_id = i + 1, title = ("ノート%02d"):format(i) }
      graph.edges[i] = { source_id = 1, target_id = i + 1 }
   end
   vim.o.columns, vim.o.lines = 80, 24
   vim.cmd("Track graph")
   pending({ graph = graph, read_state = { partial = true } })
   map = wait_for_graph("Hub")
   list = api.nvim_get_current_buf()
   assert(api.nvim_buf_line_count(list) == 96)
   assert(api.nvim_win_get_config(0).title[1][1]:find("Partial"))
   keys("/ノート96<CR>")
   api.nvim_exec_autocmds("CursorMoved", { buffer = list })
   local heading = api.nvim_win_get_config(vim.fn.bufwinid(map)).title[1][1]
   assert(heading:find("%d+%-96/96") and heading:find("ノート96"), heading)
   assert(text(map):find("●"))
   vim.o.columns = 40
   api.nvim_exec_autocmds("VimResized", { buffer = list })
   assert(not api.nvim_buf_is_valid(map) and api.nvim_get_current_line():find("ノート96"))
   vim.o.columns = 80
   api.nvim_exec_autocmds("VimResized", { buffer = list })
   assert(text(wait_for_graph("Hub")):find("●"))
   assert(requests == 1, "motion and resize should reuse the graph")
   keys("q")

   -- A late callback after dismissal must never steal the next window.
   vim.cmd("Track graph")
   keys("q")
   assert(cancelled)
   pending({ graph = { center_id = 1, nodes = {}, edges = {} } })
   assert(#api.nvim_list_wins() == 1 and api.nvim_get_current_win() == origin)
end

local ok, err = xpcall(test, debug.traceback)
vim.fn.delete(root, "rf")
if not ok then
   print("track-e2e: FAIL: " .. err)
   vim.cmd("cquit 1")
end
print("track-e2e: PASS graph")
vim.cmd("qa!")
