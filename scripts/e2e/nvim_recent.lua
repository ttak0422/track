-- Real CLI, Telescope and editor aliases, isolated from the user's vault and history.
local api, uv = vim.api, vim.uv
local root = vim.fn.tempname()
vim.fn.mkdir(root, "p")
root = assert(uv.fs_realpath(root))
local vault = root .. "/vault"
vim.env.XDG_STATE_HOME = root .. "/state"
vim.env.TRACK_CONFIG = root .. "/config.yml"
vim.env.TRACK_EDITOR_VIEW = root .. "/view"
vim.fn.writefile({ "cache_dir: " .. root .. "/cache" }, vim.env.TRACK_CONFIG)
vim.o.hidden = true
vim.o.shadafile = root .. "/test.shada"
require("track").setup({ vault_dir = vault, watch_interval_ms = 0 })
vim.cmd("runtime plugin/telescope.lua")
require("telescope").setup({ defaults = { layout_config = { preview_cutoff = 0 } } })
require("telescope").load_extension("track")
local actions = require("telescope.actions")
local state = require("telescope.actions.state")
local client = require("track.client")
local editor = require("track.editor_view")
local messages = {}
vim.notify = function(msg) messages[#messages + 1] = msg end

local function run(...)
   local data, err = client.run_json({ ... })
   return assert(data, err)
end

local function wait(test, reason)
   if not vim.wait(5000, test, 10) then error(reason .. ": " .. vim.inspect(messages)) end
end

local function picker(command, titles)
   vim.cmd(command)
   local prompt, view
   wait(function()
      if vim.bo.filetype ~= "TelescopePrompt" then return end
      prompt = api.nvim_get_current_buf()
      view = state.get_current_picker(prompt)
      return view and view.manager and view.manager:num_results() == #titles and state.get_selected_entry()
   end, command)
   for i, title in ipairs(titles) do
      local entry = view.manager:get_entry(i)
      assert(entry.display == title, command .. ": expected " .. title .. ", got " .. entry.display)
   end
   return prompt, view
end

local function preview(view, text)
   wait(function()
      if not view.preview_win then return end
      local buf = api.nvim_win_get_buf(view.preview_win)
      return api.nvim_buf_get_lines(buf, 0, 1, false)[1] == text
   end, "preview did not load " .. text)
end

local function test()
   run("init")
   vim.cmd("Track recent_opened")
   assert(messages[#messages]:find("no recently opened notes"))
   local page = run("new", "--id", "101", "--title", "古いページ", "--body", "page text")
   local record = run("new", "--id", "202", "--kind", "record", "--title", "根拠", "--body", "record text")
   local fresh = run("new", "--id", "303", "--title", "New page", "--body", "preview only")
   local journal = run("journal")
   local now = os.time() + 60
   assert(uv.fs_utime(page.path, now, now))
   local order = { "New page", "根拠", "古いページ" }
   local prompt, view = picker("Track recent_created", order)
   assert(state.get_selected_entry().value.path == fresh.path)
   preview(view, "preview only")
   actions.close(prompt)
   messages = {}
   vim.cmd("Track recent_opened")
   assert(messages[1] and messages[1]:find("no recently opened notes"), "preview recorded as a visit")

   vim.cmd.edit(vim.fn.fnameescape(page.path))
   local buf = api.nvim_get_current_buf()
   assert(api.nvim_buf_get_name(buf) ~= page.path)
   api.nvim_buf_set_lines(buf, 0, -1, false, { "unsaved changes" })
   editor.open(journal.path)
   editor.open(record.path)
   vim.cmd.buffer(buf)
   local opened = { "古いページ", "根拠", tostring(journal.id) }
   prompt, view = picker("Telescope track recent_opened", opened)
   assert(view.manager:get_entry(1).path == api.nvim_buf_get_name(buf))
   view:set_prompt("根拠")
   wait(function()
      return view.manager:num_results() == 1 and state.get_selected_entry()
         and state.get_selected_entry().value.path == record.path
   end, "filter by title")
   actions.select_default(prompt)
   assert(uv.fs_realpath(api.nvim_buf_get_name(0)) == record.path)
   prompt, view = picker("Track recent_opened", { "根拠", "古いページ", tostring(journal.id) })
   view:set_prompt("古い")
   wait(function()
      return view.manager:num_results() == 1 and state.get_selected_entry()
         and state.get_selected_entry().value.path == page.path
   end, "filter for split")
   actions.select_vertical(prompt)
   assert(api.nvim_get_current_buf() == buf and api.nvim_get_current_line() == "unsaved changes")
   vim.cmd.close()
   actions.close(picker("Telescope track recent_created", order))

   -- The same ID belongs to a different note in another vault.
   vim.env.TRACK_VAULT = root .. "/other"
   run("init")
   local other = run("new", "--id", "101", "--title", "Other")
   vim.env.TRACK_VAULT = vault
   editor.open(other.path)
   actions.close(picker("Track recent_created", { "Other" }))
   actions.close(picker("Track recent_opened", { "Other" }))
   vim.cmd.enew()
   -- Discard all Lua history. The list must survive without storing titles or aliases.
   package.loaded["track.recent"] = nil
   require("track.recent").setup()
   prompt, view = picker("Track recent_opened", { "根拠", "古いページ", tostring(journal.id) })
   preview(view, "record text")
   actions.close(prompt)
   vim.cmd("bwipeout! " .. buf)
   run("rename", "--id", "101", "--to", "Renamed")
   run("rm", "--id", "202")
   actions.close(picker("Track recent_opened", { "Renamed", tostring(journal.id) }))

   -- Without Telescope the same command offers safe, cancellable vim.ui choices.
   package.loaded.telescope = nil
   package.preload.telescope = function() error("no Telescope") end
   local choice
   vim.ui.select = function(items, opts, cb)
      choice = { items = items, title = opts.format_item(items[1]), choose = cb }
   end
   local function select_list(order)
      choice = nil
      vim.cmd("Track recent_" .. order)
      wait(function() return choice end, "no fallback for " .. order)
   end
   select_list("opened")
   assert(choice.title == "Renamed" and #choice.items == 2)
   choice.choose(nil)
   assert(api.nvim_buf_get_name(0) == "")
   select_list("opened")
   choice.choose(choice.items[1])
   assert(uv.fs_realpath(api.nvim_buf_get_name(0)) == page.path)
   select_list("created")
   assert(choice.title == "New page")
   run("rm", "--id", "303")
   choice.choose(choice.items[1])
   assert(uv.fs_realpath(api.nvim_buf_get_name(0)) == page.path and not uv.fs_stat(fresh.path))
   assert(messages[#messages]:find("unavailable"))

   -- A private session uses numeric paths and neither reads nor writes the
   -- previous visit list. Direct edits are visits even without a Track command.
   vim.cmd.enew()
   vim.o.shadafile = "NONE"
   require("track.config").setup({ editor_view = false })
   messages = {}
   vim.cmd("Track recent_opened")
   assert(messages[1] and messages[1]:find("no recently opened notes"))
   for id = 401, 501 do
      local path = vault .. "/page/" .. id .. ".md"
      vim.fn.writefile({ "body" }, path)
      vim.fn.writefile({ "version: 8", "title: Page " .. id }, vault .. "/.track/notes/" .. id .. ".yaml")
      vim.cmd.edit(vim.fn.fnameescape(path))
   end
   vim.cmd.edit(vim.fn.fnameescape(vault .. "/page/403.md"))
   select_list("created")
   assert(#choice.items == 100 and choice.title == "Page 501" and choice.items[100].note_id == 402)
   select_list("opened")
   assert(#choice.items == 100 and choice.title == "Page 403" and choice.items[100].note_id == 402)
   assert(uv.fs_unlink(vault .. "/page/501.md"))
   run("reindex")
   select_list("opened")
   assert(#choice.items == 99 and choice.items[2].note_id == 500)
   assert(messages[#messages]:find("incomplete list"))

   -- Restoring ShaDa cannot publish the private visits into the usual list.
   vim.o.shadafile = root .. "/test.shada"
   select_list("opened")
   assert(#choice.items == 2 and choice.title == "Renamed")
end

local ok, err = xpcall(test, debug.traceback)
vim.o.shadafile = "NONE"
vim.fn.delete(root, "rf")
if not ok then
   print(err)
   vim.cmd("cquit 1")
end
print("track-e2e: PASS recently created and opened notes")
vim.cmd("qa!")
