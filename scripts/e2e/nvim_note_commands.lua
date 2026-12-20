-- Standalone: TRACK_TEST_BIN=/path/to/track nvim --headless -u NONE -i NONE -l scripts/e2e/nvim_note_commands.lua
-- Real isolated v1 vault, alias paths and CLI. No desktop clipboard is accessed.
-- In CI keep the Nix plugin first so its client uses the bundled CLI.
if vim.env.TRACK_TEST_BIN then vim.opt.rtp:prepend(vim.fn.getcwd()) end
vim.o.hidden = true
local api = vim.api
local root = vim.fn.tempname()
vim.fn.mkdir(root, "p")
root = assert(vim.uv.fs_realpath(root))
vim.env.TRACK_CONFIG = root .. "/config.yml"
vim.env.TRACK_VAULT = root .. "/vault"
vim.env.TRACK_EDITOR_VIEW = root .. "/view"
vim.fn.writefile({ "cache_dir: " .. root .. "/cache" }, vim.env.TRACK_CONFIG)
require("track.config").setup({ vault_dir = vim.env.TRACK_VAULT })
local client = require("track.client")
if vim.env.TRACK_TEST_BIN then client.bin = function() return vim.env.TRACK_TEST_BIN end end
local editor = require("track.editor_view")
local title = require("track.title")
local statusline = require("track.statusline")
require("track.commands").setup()
title.setup()

local function call(...)
   local data, err = client.run_json({ ... })
   return assert(data, err)
end
local function eq(actual, expected)
   assert(vim.deep_equal(actual, expected), "Expected " .. vim.inspect(expected) .. ", got " .. vim.inspect(actual))
end
local function lines()
   return api.nvim_buf_get_lines(0, 0, -1, false)
end
local function set(text)
   api.nvim_buf_set_lines(0, 0, -1, false, text)
end
local function enter(row, col)
   api.nvim_win_set_cursor(0, { row, col })
   api.nvim_feedkeys(api.nvim_replace_termcodes("<CR>", true, false, true), "x", false)
end
local notifications = {}
vim.notify = function(message) notifications[#notifications + 1] = message end

local function test()
   eq(statusline.get(), nil)
   call("init")
   vim.fn.writefile({ "link_format: id-v1" }, vim.env.TRACK_VAULT .. "/.track/config.yml")
   local record = call("new", "--kind", "record", "--title", "Target", "--tag", "proj/track")
   local source = call("new", "--title", "Source", "--body", "one two three", "--tag", "a,b")
   local buf = assert(editor.open(source.path))
   assert(api.nvim_buf_get_name(buf) ~= source.path)
   local metadata = call("meta", "--path", source.path, "--set", "k=v")
   title.attach(buf, metadata)
   local snapshot = statusline.get()
   eq(snapshot, { id = source.id, title = "Source", kind = "page", tags = 2, words = 3, properties = 1 })
   snapshot.title = "changed by consumer"
   eq(statusline.get(buf).title, "Source")

   -- Copy an explicit range. A collision, cancellation, or changed source cannot remove text.
   local original = { "前あいう後", "  quoted  ", "", "日本語" }
   set(original)
   eq(statusline.get().words, vim.fn.wordcount().words)
   vim.cmd("2,4Track extract --copy Side page")
   eq(lines(), original)
   eq(vim.fn.readfile(call("resolve", "--term", "Side page").path), { "  quoted  ", "", "日本語" })
   vim.cmd("2,4Track extract Side page")
   eq(lines(), original)
   local submit
   vim.ui.input = function(_, cb) submit = cb end
   vim.cmd("2,4Track extract")
   submit(nil)
   eq(lines(), original)
   vim.cmd("2,4Track extract")
   set({ "changed while prompting" })
   submit("Should not exist")
   eq(lines(), { "changed while prompting" })
   eq(call("resolve", "--term", "Should not exist").found, false)

   -- Character selection ends on a multibyte character. Preserve both surrounding characters.
   set(original)
   vim.bo.undolevels = vim.bo.undolevels
   vim.cmd.normal({ args = { "gg0lvll\027" }, bang = true })
   vim.cmd("'<,'>Track extract 日本語")
   local dest = call("resolve", "--term", "日本語")
   eq(vim.fn.readfile(dest.path), { "あいう" })
   eq(lines(), { "前[[id:" .. dest.note_id .. "|日本語]]後", original[2], original[3], original[4] })
   eq(vim.fn.readfile(source.path), { "one two three" })
   assert(vim.bo.modified)
   vim.cmd("silent undo")
   eq(lines(), original)
   eq(vim.fn.readfile(dest.path), { "あいう" })
   vim.o.selection = "exclusive"
   vim.cmd.normal({ args = { "gg0lvll\027" }, bang = true })
   vim.cmd("'<,'>Track extract --copy Exclusive")
   eq(vim.fn.readfile(call("resolve", "--term", "Exclusive").path), { "あい" })
   vim.o.selection = "inclusive"
   vim.cmd("2,4Track extract Multiline")
   local multi = call("resolve", "--term", "Multiline")
   eq(vim.fn.readfile(multi.path), { "  quoted  ", "", "日本語" })
   eq(lines()[2], "[[id:" .. multi.note_id .. "|Multiline]]")

   -- Capture clipboard reads only. The actual CLI copies the binary including NUL and CRLF.
   local system, executable = vim.system, vim.fn.executable
   local clipboard
   vim.fn.executable = function(name) return name == "xclip" and 1 or executable(name) end
   vim.system = function(cmd, opts, cb)
      if cmd[1] == client.bin() then return system(cmd, opts, cb) end
      assert(not opts.text, "clipboard must be binary")
      clipboard = cb
   end
   local png = vim.base64.decode("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+aI2UAAAAASUVORK5CYII=")
   set({ "前後" })
   api.nvim_win_set_cursor(0, { 1, #"前" })
   vim.cmd("Track paste_image")
   clipboard({ code = 0, stdout = png })
   assert(vim.wait(3000, function() return lines()[1]:find("assets", 1, true) end), vim.inspect(notifications))
   local ref = assert(lines()[1]:match("^前!%[%]%((%.%./assets/[^/]+%.png)%)後$"))
   local path = vim.fs.joinpath(vim.fs.dirname(source.path), ref)
   eq(vim.uv.fs_realpath(vim.fs.joinpath(vim.fs.dirname(api.nvim_buf_get_name(buf)), ref)), vim.uv.fs_realpath(path))
   local fd = assert(vim.uv.fs_open(path, "r", 0))
   eq(vim.uv.fs_read(fd, #png + 1, 0), png)
   vim.uv.fs_close(fd)
   vim.cmd("Track paste_image")
   clipboard({ code = 0, stdout = "plain text" })
   assert(vim.wait(1500, function() return notifications[#notifications]:find("PNG", 1, true) end))
   vim.cmd("Track paste_image")
   set({ "changed while reading clipboard" })
   clipboard({ code = 0, stdout = png })
   assert(vim.wait(1500, function() return notifications[#notifications]:find("source changed", 1, true) end))
   eq(lines(), { "changed while reading clipboard" })
   eq(#vim.fn.readdir(vim.env.TRACK_VAULT .. "/assets"), 1)
   vim.system, vim.fn.executable = system, executable

   -- Exercise the expression mapping under textlock, including a link within a heading.
   vim.keymap.set("n", "<CR>", require("track.follow").smart_action, { expr = true, buffer = buf })
   set({ "# First", "~~~~", "## Hidden", "#proj/track", "~~~", "~~~~", "## Second", "参照 #proj/track", "`#proj/track`", "## [Target](../record/" .. record.id .. ".md)" })
   local headings, hits
   package.loaded.telescope = nil
   package.preload.telescope = function() error("exercise built-in picker") end
   vim.ui.select = function(items, opts, cb)
      if opts.prompt == "Note headings" then headings = items; cb(items[2])
      else hits = items end
   end
   enter(1, 2)
   assert(vim.wait(1500, function() return headings ~= nil end))
   eq(headings, { 1, 7, 10 })
   eq(api.nvim_win_get_cursor(0), { 7, 0 })
   for _, row in ipairs({ 3, 4, 9 }) do
      api.nvim_win_set_cursor(0, { row, 3 })
      eq(require("track.follow").smart_action(), "<CR>")
   end
   enter(8, #"参照 #proj/tr")
   assert(vim.wait(3000, function() return hits ~= nil end), vim.inspect(notifications))
   eq(hits[1].title, "Target")
   enter(10, 5)
   assert(vim.wait(3000, function() return api.nvim_get_current_buf() ~= buf end), vim.inspect(notifications))
   eq(vim.uv.fs_realpath(api.nvim_buf_get_name(0)), record.path)
   eq(api.nvim_buf_get_name(0), editor.info(record.path).editor_path)

   -- A client can move an open Record, preserving its ID and unsaved text.
   local alias = api.nvim_buf_get_name(0)
   local moved = record.path:gsub("/record/", "/page/")
   assert(moved ~= record.path)
   api.nvim_buf_set_lines(0, 0, -1, false, { "kept during move" })
   assert(vim.uv.fs_rename(record.path, moved))
   eq(editor.info(moved).editor_path, alias)
   assert(editor.validate(api.nvim_get_current_buf()))
   eq(vim.b.track_canonical_path, moved)
   vim.cmd.write()
   eq(vim.fn.readfile(moved)[1], "kept during move")
   assert(not vim.uv.fs_stat(record.path))

   local earlier = call("journal", "--offset", "-2")
   local later = call("journal", "--offset", "-1")
   local function date(id)
      return (tostring(id):gsub("(%d%d%d%d)(%d%d)(%d%d)", "%1-%2-%3"))
   end
   local dates
   vim.ui.select = function(items, _, cb) dates = items; cb(items[2]) end
   vim.cmd("Track journals " .. date(earlier.id) .. " " .. date(later.id))
   eq(dates, { date(later.id), date(earlier.id) })
   eq(vim.uv.fs_realpath(api.nvim_buf_get_name(0)), earlier.path)
   vim.ui.select = function(items, _, cb) dates = items; cb(nil) end
   vim.cmd("Track journals " .. date(later.id))
   eq(dates, { date(call("journal").id), date(later.id) })
   dates = nil
   vim.cmd("Track journals 2026-02-29")
   eq(dates, nil)
end

local ok, err = xpcall(test, debug.traceback)
vim.fn.delete(root, "rf")
assert(ok, err)
print("track-e2e: PASS Neovim note commands")
