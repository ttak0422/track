-- The header shows only badges. The title remains available for copying.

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
local created, cerr = client.run_json({ "open", "--title", "Virt line title", "--body", "first body line" })
assert_true(created ~= nil, "create note failed: " .. tostring(cerr))

vim.cmd.edit(vim.fn.fnameescape(created.path))
local buf = vim.api.nvim_get_current_buf()

local ns = vim.api.nvim_create_namespace("track_title")
local details
assert_true(vim.wait(5000, function()
   local marks = vim.api.nvim_buf_get_extmarks(buf, ns, 0, -1, { details = true })
   if #marks == 1 then details = marks[1][4] end
   return details ~= nil
end, 50), "expected a single header extmark")

local lines = details.virt_lines
assert_true(details.virt_lines_above and not details.virt_text, "header must sit above the body: " .. vim.inspect(details))
assert_true(lines and #lines == 1 and lines[1][1][1] == "Page", "expected one badge row: " .. vim.inspect(lines))
assert_true(not vim.inspect(lines):find("Virt line title", 1, true), "header repeated the title")

-- Neovim needs a filler row to show the badges above the first line.
local view = vim.fn.winsaveview()
assert_true(view.topline == 1, "the note must open at the top: " .. vim.inspect(view))
assert_true(view.topfill == 1, "expected one row above line 1: " .. vim.inspect(view))

-- A split starts from topfill = 0, so the new window must reserve the row on its own.
vim.cmd("split")
assert_true(vim.fn.winsaveview().topfill == 1, "the split lost the badge row: " .. vim.inspect(vim.fn.winsaveview()))
vim.cmd("close")

-- The first body line must still be the buffer's line 1.
assert_true(vim.api.nvim_buf_get_lines(buf, 0, 1, false)[1] == "first body line", "body line 1 was overwritten")

-- Splitting the first line must leave the header anchored to the start of the buffer.
vim.api.nvim_buf_set_text(buf, 0, 0, 0, 0, { "typed", "" })
local moved = vim.api.nvim_buf_get_extmarks(buf, ns, 0, -1, {})[1]
assert_true(moved[2] == 0, "the header left the first line after an edit: " .. vim.inspect(moved))
vim.cmd("undo")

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

print("track-e2e: PASS nvim badge row and title copy")
vim.cmd("qa!")
