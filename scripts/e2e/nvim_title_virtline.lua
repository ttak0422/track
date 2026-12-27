-- Badges and dates share a row. The title remains available for copying.

local function fail(message)
   print("track-e2e: FAIL: " .. message)
   vim.cmd("cquit 1")
end

local function assert_true(ok, message)
   if not ok then
      fail(message)
   end
end

local vault = vim.env.TRACK_VAULT
assert_true(vault and vault ~= "", "TRACK_VAULT is required")

local client = require("track.client")

-- Use a nonempty first line to catch overlays that obscure the body.
local created, cerr = client.run_json({
   "open", "--title", "Virt line title", "--body", "first body line", "--tag", "日本",
})
assert_true(created ~= nil, "create note failed: " .. tostring(cerr))
local meta = assert(client.run_json({ "meta", "--path", created.path }))
local old = os.time({ year = 2020, month = 2, day = 3, hour = 4, min = 5 })
assert(vim.uv.fs_utime(created.path, old, old))

vim.o.columns = 80
vim.wo.number = true
vim.wo.signcolumn = "auto"
-- Opening a note must not wait for a cold index. FileType and the plugin's
-- startup scan may both run before the first metadata response.
local sync, async = client.run_json, client.run_json_async
local reads, waits = 0, 0
client.run_json = function(args, ...)
   if args[1] == "meta" then waits = waits + 1 end
   return sync(args, ...)
end
client.run_json_async = function(args, ...)
   if args[1] == "meta" then reads = reads + 1 end
   return async(args, ...)
end
vim.cmd.edit(vim.fn.fnameescape(created.path))
local buf = vim.api.nvim_get_current_buf()
assert_true(waits == 0, "opening a note waited for metadata")

local ns = vim.api.nvim_create_namespace("track_title")
local details
assert_true(vim.wait(5000, function()
   local marks = vim.api.nvim_buf_get_extmarks(buf, ns, 0, -1, { details = true })
   if #marks == 1 then details = marks[1][4] end
   return details ~= nil
end, 50), "expected a single header extmark")
client.run_json, client.run_json_async = sync, async
assert_true(waits == 0 and reads == 1, ("metadata requests: %d synchronous, %d asynchronous"):format(waits, reads))

local lines = details.virt_lines
assert_true(details.virt_lines_above and not details.virt_text, "header must sit above the body: " .. vim.inspect(details))
assert_true(lines and #lines == 1 and lines[1][2][1] == "Page", "expected one badge row: " .. vim.inspect(lines))
assert_true(not vim.inspect(lines):find("Virt line title", 1, true), "header repeated the title")
local updated = "Updated 2020-02-03 04:05"
local dates = "Created " .. meta.created .. " · " .. updated
assert_true(lines[1][#lines[1]][1] == dates, "wrong dates: " .. vim.inspect(lines))

-- Neovim needs a filler row to show the badges above the first line.
local view = vim.fn.winsaveview()
assert_true(view.topline == 1, "the note must open at the top: " .. vim.inspect(view))
assert_true(view.topfill == 1, "expected one row above line 1: " .. vim.inspect(view))

-- A split starts from topfill = 0, so the new window must reserve the row on its own.
vim.cmd("split")
assert_true(vim.fn.winsaveview().topfill == 1, "the split lost the badge row: " .. vim.inspect(vim.fn.winsaveview()))
vim.cmd("close")

-- Check actual cells, including a wide tag and the number column. The same
-- buffer can have room for different amounts of detail in different splits.
local function check_header(win, suffix)
   vim.cmd.redraw()
   local info = vim.fn.getwininfo(win)[1]
   local cells = {}
   for col = info.wincol, info.wincol + info.width - 1 do
      table.insert(cells, vim.fn.screenstring(info.winrow, col))
   end
   local row = table.concat(cells)
   assert_true(row:find("Page", 1, true), "missing badges: " .. row)
   if suffix then
      assert_true(vim.endswith(row, suffix), "expected right-aligned " .. suffix .. ": " .. row)
   else
      assert_true(not row:find("Created") and not row:find("Updated"), "partial date: " .. row)
   end
end
local original = vim.api.nvim_get_current_win()
check_header(original, dates)
local signs = vim.api.nvim_create_namespace("test_header_signs")
vim.api.nvim_buf_set_extmark(buf, signs, 0, 0, { sign_text = "+" })
check_header(original, dates)
vim.api.nvim_buf_clear_namespace(buf, signs, 0, -1)
vim.cmd("20vsplit")
local split = vim.api.nvim_get_current_win()
check_header(split)
check_header(original, updated)
vim.cmd("vertical resize 56")
vim.api.nvim_exec_autocmds("WinResized", {})
check_header(split, updated)
check_header(original)
vim.cmd("close")
check_header(original, dates)

-- The first body line must still be the buffer's line 1.
assert_true(vim.api.nvim_buf_get_lines(buf, 0, 1, false)[1] == "first body line", "body line 1 was overwritten")

-- Splitting the first line must leave the header anchored to the start of the buffer.
vim.api.nvim_buf_set_text(buf, 0, 0, 0, 0, { "typed", "" })
local moved = vim.api.nvim_buf_get_extmarks(buf, ns, 0, -1, {})[1]
assert_true(moved[2] == 0, "the header left the first line after an edit: " .. vim.inspect(moved))
vim.cmd("undo")
vim.cmd("silent write")
local saved = os.date("Updated %Y-%m-%d %H:%M", vim.fn.getftime(created.path))
check_header(original, "Created " .. meta.created .. " · " .. saved)

-- copy_title copies the cached title string into the + register. Headless CI has no clipboard
-- provider, so capture the value passed to setreg instead of reading the register back.
local copied
local orig_setreg = vim.fn.setreg
vim.fn.setreg = function(reg, val)
   if reg == "+" then
      copied = val
      return 0
   end
   return orig_setreg(reg, val)
end
require("track.title").copy_title()
assert_true(copied == "Virt line title", "copy_title did not copy the title: " .. vim.inspect(copied))

-- A metadata edit can finish while an earlier read is pending. A second
-- attach must share that read, and the edit must cancel it before rendering.
local title = require("track.title")
local started, cancelled = 0, 0
client.run_json_async = function(args, ...)
   if args[1] ~= "meta" then return async(args, ...) end
   started = started + 1
   return function() cancelled = cancelled + 1 end
end
title.prefetch(buf)
assert_true(vim.wait(1000, function() return started == 1 end), "no pending title request")
title.prefetch(buf)
assert_true(cancelled == 0, "repeated attach restarted the read")
title.attach(buf, vim.tbl_extend("force", meta, { title = "Saved title" }))
client.run_json_async = async
assert_true(cancelled == 1 and title.metadata(buf).title == "Saved title", "save lost to the pending read")

print("track-e2e: PASS nvim header dates, badges and title copy")
vim.cmd("qa!")
