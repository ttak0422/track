-- Exercise the real Telescope picker with an isolated, deliberately slow CLI.
-- No user vault or actual track process is accessed.
local function check(ok, message)
   if not ok then error(message, 0) end
end
local tmp = vim.fn.tempname()
vim.fn.mkdir(tmp, "p")
local started, finished = tmp .. "/started", tmp .. "/finished"
local note = tmp .. "/note.md"
vim.fn.writefile({ "example" }, note)
local payload = vim.json.encode({ cached = true, results = { { title = "早い", path = note, note_id = 1 } } })
local clipped = vim.json.encode({ cached = true, results = { { title = "First", path = note, note_id = 1 } }, truncated = true })
local refreshes, ready = tmp .. "/refreshes", tmp .. "/ready"
local previous = vim.json.encode({ cached = true, results = { { title = "Before sync", path = note, note_id = 1 } } })
local executable = tmp .. "/mock track"
vim.fn.writefile({
   "#!/bin/sh",
   'if [ "$2" = --refresh-only ]; then',
   '  echo checking >> "' .. refreshes .. '"',
   '  ticks=0; while [ ! -f "' .. ready .. '" ] && [ "$ticks" -lt 250 ]; do ticks=$((ticks+1)); sleep 0.02; done',
   '  printf \'%s\\n\' \'{"refreshed":true,"active_vault":"lab"}\'',
   'elif [ "$2" != --cached ]; then exit 2',
   'elif [ "$6" = slow ]; then',
   '  touch "' .. started .. '"',
   '  sleep 1',
   '  touch "' .. finished .. '"',
   '  printf \'%s\\n\' \'{"cached":true,"results":[]}\'',
   'elif [ "$6" = zero ]; then',
   '  printf \'%s\\n\' \'{"cached":true,"results":[]}\'',
   'elif [ "$6" = partial ]; then',
   '  printf \'%s\\n\' \'{"cached":true,"results":[],"read_state":{"partial":true}}\'',
   'elif [ "$6" = clipped ]; then',
   "  printf '%s\\n' '" .. clipped .. "'",
   'elif [ "$6" = failure ]; then',
   '  echo bad >&2; exit 1',
   'elif [ ! -f "' .. ready .. '" ]; then',
   "  printf '%s\\n' '" .. previous .. "'",
   'else',
   "  printf '%s\\n' '" .. payload .. "'",
   'fi',
}, executable)
vim.fn.setfperm(executable, "rwx------")
require("track.client").bin = function() return executable end
package.loaded["track.vault"] = { current_name = function() error("synchronous vault lookup") end }
local created, opened, copied = {}, {}, {}
package.loaded["track.create"] = { open_page = function(title) created[#created + 1] = title end }
require("track.editor_view").open = function(path) opened[#opened + 1] = path; return true end
require("track.editor_view").copy_link = function(path) copied[#copied + 1] = path end

require("track.telescope").search_title({ cache_picker = { num_pickers = 1, limit_entries = 100, ignore_empty_prompt = false } })
local state = require("telescope.actions.state")
local actions = require("telescope.actions")
local prompt = vim.api.nvim_get_current_buf()
local picker = state.get_current_picker(prompt)
check(picker ~= nil, "search picker did not open")
picker:set_prompt("slow")
check(vim.wait(5000, function() return vim.uv.fs_stat(started) ~= nil end, 10), "slow CLI did not start")
-- This assertion fails with the old synchronous finder: by the time Neovim can
-- observe the start marker, the sleep has ended and the finish marker exists.
check(not vim.uv.fs_stat(finished), "slow CLI blocked Neovim's event loop")
actions.select_default(prompt)
check(vim.api.nvim_buf_is_valid(prompt) and #created == 0 and #opened == 0, "Enter during search acted on a transient empty list")
picker:set_prompt("早い")
check(vim.wait(5000, function()
   return picker.manager and picker.manager:num_results() == 1
end, 10), "new Unicode query did not populate")
local entry = picker.manager:get_entry(1)
check(entry.value.title == "Before sync" and entry.value.path == note, "cached hit missing during refresh")
check(picker.finder.refreshing and not picker.finder:can_select("早い"), "provisional result selectable")
actions.select_default(prompt)
actions.select_horizontal(prompt)
vim.fn.setqflist({ { text = "keep previous" } })
local function export(key)
   local mapping = vim.fn.maparg(key, "i", false, true)
   mapping.callback()
   check(vim.api.nvim_get_current_buf() == prompt and vim.fn.getqflist()[1].text == "keep previous",
      key .. " replaced or opened a stale list")
end
export("<C-q>")
check(vim.wait(1000, function() return picker.finder:owns(state.get_selected_entry()) end, 10), "provisional hit not highlighted")
picker:add_selection(picker:get_selection_row())
export("<M-q>")
check(vim.api.nvim_buf_is_valid(prompt) and #created == 0 and #opened == 0, "provisional result was opened")
vim.fn.writefile({ "updated" }, ready)
check(vim.wait(5000, function()
   return picker.finder:can_select("早い") and picker.manager:num_results() == 1
      and picker.manager:get_entry(1).value.title == "早い"
end, 10), "refresh failed to replace the latest prompt")
check(not picker.finder:owns(entry), "cached entry retained after refresh")
export("<M-q>") -- a selection from the old generation must not leak through
check(picker.prompt_title == "Track page title search [lab]", "page search or active vault missing after refresh")
check(#vim.fn.readfile(refreshes) == 1, "input changes triggered extra refreshes")
-- Wait beyond the old process's delay: late completion must not clear the newer result.
vim.wait(1200, function() return false end, 10)
check(picker.manager:num_results() == 1 and picker.manager:get_entry(1).value.title == "早い", "stale completion replaced the current query")
-- Copy the current hit, then change the prompt. Before Telescope starts the new
-- finder the old highlighted entry must neither be opened nor copied.
check(vim.wait(5000, function() return picker.finder:owns(state.get_selected_entry()) end, 10), "current result was not selected")
local copy_key = vim.fn.maparg("<C-y>", "i", false, true).callback
check(type(copy_key) == "function", "copy mapping missing")
copy_key()
check(#copied == 1 and copied[1] == note, "copy did not use the current hit")
picker:set_prompt("failure")
copy_key()
check(#copied == 1, "copy used a stale selection")
actions.select_default(prompt)
check(vim.api.nvim_buf_is_valid(prompt) and #opened == 0 and #created == 0, "Enter opened a stale selection")
check(vim.wait(5000, function() return picker.finder and picker.finder.status == "error" end, 10), "failure was not reported")
actions.select_default(prompt)
check(vim.api.nvim_buf_is_valid(prompt) and #opened == 0 and #created == 0, "Enter after failed search acted on a transient empty list")
local function prompt_shows(label)
   for _, mark in ipairs(vim.api.nvim_buf_get_extmarks(prompt, -1, 0, -1, { details = true })) do
      for _, span in ipairs(mark[4].virt_text or {}) do
         if span[1]:find(label, 1, true) then return true end
      end
   end
end
picker:set_prompt("partial")
check(vim.wait(5000, function() return prompt_shows("Partial") end, 10), "partial read was not visible")
actions.select_default(prompt)
check(vim.api.nvim_buf_is_valid(prompt) and #created == 0, "incomplete search created a duplicate note")
picker:set_prompt("clipped")
check(vim.wait(5000, function() return prompt_shows("Top 1") end, 10), "truncation was not visible")
check(not prompt_shows("Partial"), "previous prompt's status is still visible")
picker:set_prompt("zero")
check(vim.wait(5000, function() return picker.finder:can_select("zero") and not prompt_shows("Top 1") end, 10), "empty search did not complete")
actions.select_default(prompt)
check(#created == 1 and created[1] == "zero" and #opened == 0, "successful empty search did not create the prompted title")

require("telescope.builtin").resume()
prompt = vim.api.nvim_get_current_buf()
picker = state.get_current_picker(prompt)
check(vim.wait(5000, function()
   return picker and not picker.cache_picker.is_cached and picker.finder:can_select("zero")
end, 10), "cached search did not resume")
check(#vim.fn.readfile(refreshes) == 2, "resume must start a new refresh")
picker:set_prompt("早い")
check(vim.wait(5000, function()
   local entry = state.get_selected_entry()
   return picker.finder:can_select("早い") and entry and picker.finder:owns(entry)
end, 10), "new result was not selected")
-- Disabling the readable view must not allow :edit to create an absent target.
vim.env.TRACK_EDITOR_VIEW = ""
vim.fn.delete(note)
actions.select_default(prompt)
actions.select_vertical(prompt)
export("<C-q>")
check(vim.api.nvim_buf_is_valid(prompt) and #opened == 0 and #created == 1, "missing cached path was opened")
vim.fn.writefile({ "example" }, note)
actions.select_default(prompt)
check(#opened == 1 and opened[1] == note, "Enter did not open the selected result")
print("track-e2e: PASS telescope asynchronous search")
vim.cmd("qa!")
