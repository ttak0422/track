-- Real LSP and real extmarks. Check the scope of redraws without a timing threshold.
local api = vim.api
local base = vim.fn.tempname()
vim.env.TRACK_VAULT, vim.env.TRACK_CONFIG = base .. "/vault", base .. "/config.yml"
vim.fn.mkdir(base, "p")
vim.fn.writefile({ "cache_dir: " .. base .. "/cache" }, vim.env.TRACK_CONFIG)
local function cli(...)
   local result, err = require("track.client").run_json({ ... })
   return assert(result, err)
end
cli("init")
cli("new", "--title", "A", "--body", "Target")
local lines = {
   "Start", "[[A|日本語]] [[A]]", "> [!TIP] [[A]]", "> [[A]]", "plain",
   "~~~~lua", "[[A]]", "~~~", "[[A]]", "~~~~", "[[A]]", "End",
}
for _ = 1, 150 do table.insert(lines, "[[A]] [[A]] [[A]]") end
local note = cli("new", "--title", "Links", "--body", table.concat(lines, "\n"))
require("track").setup({ watch_interval_ms = 0, editor_view = false })
vim.cmd.edit(vim.fn.fnameescape(note.path))
vim.bo.filetype = "markdown"
local buf = api.nvim_get_current_buf()
local ns = api.nvim_get_namespaces().track_lsp_links
local function marks(row)
   return api.nvim_buf_get_extmarks(buf, ns, { row, 0 }, { row, -1 }, { details = true })
end
local function count(row, field, value)
   local n = 0
   for _, mark in ipairs(marks(row)) do
      if mark[4][field] == value then n = n + 1 end
   end
   return n
end
local function underlines(row) return count(row, "hl_group", "TrackLink") end
local function concealed(row) return count(row, "conceal", "") end
local function fire(event, data)
   api.nvim_exec_autocmds(event, { buffer = buf, group = "track_lsp_buf_" .. buf, data = data })
end
local function move(row, col)
   api.nvim_win_set_cursor(0, { row + 1, col })
   fire("CursorMoved")
end
local function replace(row, text)
   api.nvim_buf_set_lines(buf, row, row + 1, false, { text })
   fire("TextChanged")
end

assert(vim.wait(5000, function() return underlines(100) == 3 end), "link resolution did not arrive")
local far = marks(100)
assert(underlines(1) == 2 and concealed(1) == 4)
assert(#marks(6) == 0 and #marks(8) == 0 and underlines(10) == 1)
local get_lines = api.nvim_buf_get_lines
local read = 0
api.nvim_buf_get_lines = function(...)
   local result = get_lines(...)
   read = read + #result
   return result
end
move(1, 0)
assert(underlines(1) == 2 and concealed(1) == 2)
assert(count(1, "end_col", #"[[A|") == 0, "cursor should reveal the display alias")
move(1, #"[[A|日本語]] ")
assert(count(1, "end_col", #"[[A|") == 1, "first link should be concealed again")
move(2, #"> [!TIP] ")
assert(concealed(1) == 4 and concealed(2) == 0)
assert(count(2, "sign_hl_group", "TrackCalloutTip") == 1)
assert(count(3, "line_hl_group", "TrackCalloutBlock") == 1)
assert(read == 0, "cursor-only moves read the document")
move(0, 0)
replace(2, "plain")
assert(#marks(2) == 0 and count(3, "line_hl_group", "TrackCalloutBlock") == 0)
assert(count(3, "sign_hl_group", "TrackCalloutTip") == 0, "displaced sign survived a line replacement")
replace(2, lines[3])
assert(count(3, "line_hl_group", "TrackCalloutBlock") == 1)
assert(vim.deep_equal(far, marks(100)), "unrelated decorations were recreated")
replace(5, "~~~")
assert(concealed(6) == 0 and concealed(8) == 2 and concealed(10) == 0)
replace(5, lines[6])
assert(concealed(8) == 0 and concealed(10) == 2)
api.nvim_buf_get_lines = get_lines
assert(read == 4, "inline changes should only fetch changed rows")

-- Hold responses so tests can deliver them after another response, an edit
-- or a buffer unload, even on a fast local machine.
local client = assert(require("track.lsp").client(buf))
local request = client.request
local replies = {}
client.request = function(self, method, params, reply, ...)
   if method ~= "textDocument/documentLink" then return request(self, method, params, reply, ...) end
   replies[#replies + 1] = reply
   return true, #replies
end
local function capture()
   fire("LspAttach", { client_id = client.id })
   return assert(replies[#replies])
end
local link = { range = { start = { line = 10, character = 2 }, ["end"] = { line = 10, character = 3 } } }
local first, second = capture(), capture()
second(nil, { link })
first(nil, {})
assert(underlines(10) == 1 and underlines(100) == 0, "out-of-order reply replaced newer results")
local stable = marks(10)
capture()(nil, { link })
assert(vim.deep_equal(stable, marks(10)), "an identical response recreated marks")
local stale = capture()
replace(10, "[[B]]")
stale(nil, { link })
assert(underlines(10) == 0 and concealed(10) == 2, "a stale result marked a same-width replacement")
replace(10, "[[A]]")
capture()(nil, { link })
local shifted = marks(10)[1][1]
api.nvim_buf_set_lines(buf, 4, 4, true, { "inserted" })
fire("TextChanged")
assert(underlines(11) == 1 and concealed(11) == 2, "insert shifted targets incorrectly")
assert(marks(11)[1][1] == shifted, "insertion repainted the rest of the document")
api.nvim_buf_set_lines(buf, 4, 5, true, {})
fire("TextChanged")
assert(underlines(10) == 1 and concealed(10) == 2, "delete shifted targets incorrectly")
assert(marks(10)[1][1] == shifted, "deletion repainted the rest of the document")
local late = capture()
client.request = request
vim.cmd("bdelete! " .. buf)
late(nil, { link })
vim.cmd.edit(vim.fn.fnameescape(note.path))
vim.bo.filetype = "markdown"
assert(api.nvim_get_current_buf() == buf)
assert(vim.wait(5000, function() return underlines(100) == 3 end), "reopened note lost its decorations")
for _, c in ipairs(vim.lsp.get_clients({ name = "track-lsp" })) do c:stop(true) end
vim.fn.delete(base, "rf")
print("Track incremental link rendering OK")
