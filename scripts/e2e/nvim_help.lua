-- Verify the installed help tags, not just the source text. This also catches
-- a new command or setup option that has no manual entry.
local function check()
   local function complete(prefix)
      return vim.fn.getcompletion("Track " .. prefix, "cmdline")
   end

   local commands = complete("")
   assert(vim.tbl_contains(commands, "help"), "missing :Track help")
   local topics = complete("help ")
   for _, command in ipairs(commands) do
      assert(vim.tbl_contains(topics, command), "missing command " .. command)
   end
   for option in pairs(require("track.config").defaults) do
      assert(vim.tbl_contains(topics, option), "missing option " .. option)
   end
   assert(vim.deep_equal(complete("help wat"), { "watch_interval_ms" }))
   assert(vim.tbl_contains(topics, "on_attach"))

   local original = vim.api.nvim_get_current_buf()
   local function at(tag)
      assert(vim.bo.buftype == "help" and vim.fn.expand("%:t") == "track.txt", tag)
      assert(vim.api.nvim_get_current_line():find("*" .. tag .. "*", 1, true), tag)
   end
   vim.cmd.Track("help")
   at("track.nvim")
   for _, topic in ipairs(topics) do
      vim.cmd.Track({ args = { "help", topic } })
      at("track-" .. topic)
   end
   vim.cmd.help(":Track")
   at(":Track")
   vim.cmd.helpclose()
   assert(vim.api.nvim_get_current_buf() == original)
   local notify, message = vim.notify, nil
   vim.notify = function(msg) message = msg end
   vim.cmd.Track({ args = { "help", "made_up_option" } })
   vim.notify = notify
   assert(message and message:find("unknown help topic", 1, true))
   assert(vim.api.nvim_get_current_buf() == original)
   assert(vim.deep_equal(complete("dump runtime ca"), { "cache" }))
   assert(not vim.tbl_contains(complete("dump runtime "), "runtime"))
   vim.cmd("Track dump runtime cache")
   assert(vim.bo.filetype == "json" and vim.bo.buftype == "nofile" and not vim.bo.swapfile)
   local report = vim.json.decode(table.concat(vim.api.nvim_buf_get_lines(0, 0, -1, false), "\n"))
   assert(#report.entries == 2 and report.entries[1].section == "runtime" and report.entries[2].section == "cache")
   assert(vim.deep_equal(vim.json.decode(require("track").dump()).entries, {}))
   vim.cmd("bwipeout!")
   print("track-e2e: checked " .. #commands .. " commands and " .. #topics .. " help topics")
end

local ok, err = xpcall(check, debug.traceback)
if not ok then
   print(err)
   vim.cmd("cquit 1")
end
vim.cmd("qa!")
